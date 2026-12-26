const assert = require('node:assert/strict')
const {randomBytes} = require('node:crypto')
const {execFileSync} = require('node:child_process')
const fs = require('node:fs')
const {chromium} = require('playwright')
const [mode,state,pin] = process.argv.slice(2)
const origin = 'https://homelabs.home.arpa:8443'

async function run(){
  const browser = await chromium.launch({executablePath:process.env.HL_CHROMIUM,args:[
    '--host-resolver-rules=MAP homelabs.home.arpa 127.0.0.1',
    '--no-proxy-server',`--ignore-certificate-errors-spki-list=${pin}`
  ]})
  try {
    const errors = []
    const page = await browser.newPage({viewport:{width:390,height:844}})
    page.on('pageerror',e=>errors.push(e.message))
    page.setDefaultTimeout(10000)
    const codeFile = state+'/setup-code'
    const pass = randomBytes(6).toString('hex')
    const submit = ()=>page.click('fieldset > button:first-of-type')
    const click = name=>page.getByRole('button',{name,exact:true}).click()
    async function checkConcealment(label){
      await page.evaluate(()=>{
        Object.defineProperty(document,'hidden',{value:true,configurable:true})
        document.dispatchEvent(new Event('visibilitychange'))
        delete document.hidden
        document.dispatchEvent(new Event('visibilitychange'))
      })
      await page.waitForSelector('.security pre',{state:'detached'})
      await click(label)
      await page.waitForSelector('.security pre')
      console.log(mode,label,'conceal and reveal OK')
    }
    const otp = (seed,at)=>execFileSync('oathtool',['--totp','-b','-N',at,'-'],{input:seed+'\n'}).toString().trim()
    async function verifyPassword(endpoint,send){
      const attempt = async()=>{
        const response = page.waitForResponse(r=>r.url()===origin+endpoint && r.request().method()==='POST')
        await send()
        return response
      }
      let response = await attempt()
      if(response.status()===429){
        const seconds = Number(response.headers()['retry-after'])
        assert(Number.isSafeInteger(seconds) && seconds>0 && seconds<=8)
        await page.getByText(`Tunggu ${seconds} detik, lalu coba lagi.`,{exact:true}).waitFor()
        console.log(endpoint,'429 Retry-After',seconds)
        await page.waitForTimeout(seconds*1000)
        response = await attempt()
      }
      assert.equal(response.status(),200)
    }
    function login(){
      return verifyPassword('/lab/access/login',async()=>{
        await page.fill('.login [name=username]','owner')
        await page.fill('.login #password',pass)
        await submit()
      })
    }
    await page.goto(origin)
    if(mode==='restart'){
      await page.waitForSelector('.login [name=username]')
      assert.equal(fs.existsSync(codeFile),false)
      assert.deepEqual(errors,[])
      console.log('Restart: login OK')
      return
    }
    await page.click('.setup .primary')
    await page.fill('#username','owner')
    await page.fill('#password',pass)
    await page.fill('#confirm',pass)
    await page.fill('#local',fs.readFileSync(codeFile,'utf8').trim())
    await page.click('.setup .primary')
    let seed
    if(mode==='enroll'){
      await click('Set up TOTP')
      seed = await page.innerText('.setup pre')
      await page.fill('#otp',otp(seed,'now - 30 seconds'))
      await page.click('.setup .primary')
      await page.waitForSelector('h1:text("Save your recovery codes")')
      assert.equal((await page.innerText('pre')).split('\n').length,8)
      await page.click('.setup .primary')
    } else {
      await click('Skip for now')
      await login()
      await page.click('.shortcuts a[href="/shield"]')
      await page.getByText('Keamanan akun · Warning').waitFor()
      console.log(mode,'TOTP not enrolled: Warning OK')
      await verifyPassword('/lab/shield/totp/enroll',async()=>{
        await page.fill('.security [name=password]',pass)
        await click('Siapkan TOTP')
      })
      seed = await page.innerText('.security pre')
      await checkConcealment('Tampilkan kunci TOTP')
      await page.fill('.security [name=code]',otp(seed,'now - 30 seconds'))
      await click('Verifikasi dan aktifkan TOTP')
      await page.waitForSelector('button:text("Sudah disimpan")')
      await checkConcealment('Tampilkan kode pemulihan')
      assert.equal((await page.innerText('.security pre')).split('\n').length,8)
      await click('Sudah disimpan')
    }
    await page.context().clearCookies()
    await page.goto(origin)
    await page.waitForSelector('.login [name=username]')
    await login()
    await page.fill('[name=code]',otp(seed,'now'))
    await submit()
    await page.click('.shortcuts a[href="/kits"]')
    await page.getByLabel('Cari aplikasi').fill('adminer')
    await page.waitForSelector('summary:has-text("Adminer")')
    const checks = [
      ['/shelves',/Inventaris tidak tersedia|Belum ada volume/],
      ['/capsules',/Data container tidak tersedia|Belum ada container terkelola/],
      ['/vaults',/Registri tidak tersedia|Belum ada koneksi/],
      ['/archive',/Repositori tidak tersedia|Belum ada repositori/],
      ['/console',/Target tidak tersedia|Belum ada container/],
      ['/links',/Akses panel|Periksa izin dan verifikasi ulang/],
      ['/controls',/Hostname sistem/],
      ['/shield',/8 kode cadangan/],
      ['/vitals',/GiB/]
    ]
    for(const [target,expected] of checks){
      await page.locator('button[aria-controls=menu]').click()
      await page.locator(`#menu a[href="${target}"]`).click()
      await page.waitForURL(origin+target)
      await page.locator('#content').getByText(expected).first().waitFor()
      if(target==='/controls')await page.getByRole('button',{name:'Periksa pembaruan'}).waitFor()
      if(target==='/shield'){
        await page.getByText('Keamanan akun · Configured').waitFor()
        console.log(mode,'TOTP enrolled, recovery codes available, current session: Configured OK')
      }
      assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),target)
      console.log(mode,target,'OK')
    }
    await click('Kunci dan keluar')
    await page.waitForSelector('.login [name=username]')
    const fresh = await browser.newPage()
    await fresh.goto(origin)
    await fresh.waitForSelector('.login [name=username]',{timeout:10000})
    assert.deepEqual(errors,[])
    console.log(mode,'MFA, catalog, logout, fresh context OK')
  } finally {await browser.close()}
}
run().catch(error=>{console.error(error.name,error.stack?.split('\n').filter(line=>line.includes('live.cjs')));process.exitCode=1})
