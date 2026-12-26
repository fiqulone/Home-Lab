const assert = require('node:assert/strict')
const path = require('node:path')
const {chromium} = require('playwright')

const dist = path.resolve(__dirname,'../../backend/internal/platform/assets/dist')
const origin = 'https://homelabs.home.arpa:8443'
const cases = [
  ['/kits','kits/catalog','Memuat katalog','Katalog masih kosong','Katalog tidak tersedia'],
  ['/shelves','shelves/volumes','Memuat…','Belum ada volume','Inventaris tidak tersedia'],
  ['/capsules','capsules','Membaca Docker','Belum ada container terkelola','Data container tidak tersedia'],
  ['/vaults','vaults/connections','Memuat koneksi','Belum ada koneksi','Registri tidak tersedia'],
  ['/archive','archive/repositories','Memeriksa repositori','Belum ada repositori','Repositori tidak tersedia'],
  ['/archive','archive/schedules','Memuat jadwal','Belum ada jadwal','Jadwal tidak tersedia'],
  ['/console','console/targets','Memuat target terminal','Belum ada container dengan izin','Target tidak tersedia']
]

async function run(){
  const browser = await chromium.launch({executablePath:process.env.HL_CHROMIUM})
  try {
    const page = await browser.newPage()
    page.setDefaultTimeout(8000)
    const errors = []
    page.on('pageerror',e=>errors.push(e.message))
    await page.addInitScript(()=>{window.EventSource=class extends EventTarget {close(){}}})
    let pending
    let target
    let current = true
    const stopped = {status:'stopped',draft:{name:'demo',image:'adminer',ports:[{host:18080}]},revision:'a'.repeat(26)}
    await page.route('**/*',route=>{
      const url = new URL(route.request().url())
      if(url.origin!==origin)return route.abort()
      const key = url.pathname
      if(!key.startsWith('/lab/'))return route.fulfill({path:path.join(dist,key.startsWith('/assets/')?key:'index.html')})
      if(key===target)return pending(route)
      const data = {
        '/lab/access/setup':{required:false},
        '/lab/access/me':{username:'owner',role:'administrator'},
        '/lab/capsules':[stopped],
        '/lab/capsules/demo':stopped,
        '/lab/passes':[{id:'one',current,createdAt:new Date().toISOString(),idleAt:new Date().toISOString()}],
        '/lab/controls':{hostname:'lab',version:'v1.9.0',preferences:{alias:'lab',locale:'id-ID',timezone:'UTC',revision:1}},
        '/lab/kits/installed':{items:[],available:true,latest:null}
      }[key] ?? []
      return route.fulfill({json:{data}})
    })
    for(const width of [1366,768,390,320]){
      await page.setViewportSize({width,height:780})
      for(const [view,endpoint,loading,empty,error] of cases){
        target='/lab/'+endpoint
        for(const status of [503,200]){
          let release
          const ready = new Promise(resolve=>{release=resolve})
          pending=async route=>{
            await ready
            await route.fulfill({status,json:{data:[]}})
          }
          await page.goto(origin+view,{waitUntil:'domcontentloaded'})
          const main = page.locator('#content')
          await main.getByText(loading).first().waitFor()
          assert.equal(await main.getByText(empty).count(),0)
          release()
          await main.getByText(status===200?empty:error).first().waitFor()
          assert.equal(await main.getByText(status===200?error:empty).count(),0)
          assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),view)
        }
      }
      target='/lab/capsules/demo/actions'
      pending=route=>route.fulfill({status:403,json:{}})
      await page.goto(origin+'/capsules')
      await page.getByRole('button',{name:/demo/}).click()
      await page.getByRole('button',{name:'Remove',exact:true}).click()
      const purge=page.getByRole('button',{name:'Hapus permanen',exact:true})
      const typed=page.getByLabel(/Ketik demo/)
      await typed.fill('other')
      assert(await purge.isDisabled())
      await typed.fill('demo')
      const sent=page.waitForRequest(req=>new URL(req.url()).pathname===target)
      await purge.click()
      assert.deepEqual((await sent).postDataJSON(),{action:'purge',draft:stopped.draft,revision:stopped.revision,confirm:'demo'})
      await page.getByText(/Operasi ditolak/).waitFor()
      target='/lab/archive/snapshots'
      const successful = {id:'a'.repeat(26),source:'notes',repository:'safe',operation:'backup',state:'success',
        started:1600000000,evidence:{localCopy:true,lockedUntil:1602592000}}
      pending=route=>route.fulfill({json:{data:[{...successful,id:'b'.repeat(26),state:'failed',started:1700000000},successful]}})
      await page.goto(origin+'/archive')
      const evidence = page.getByRole('region',{name:'Bukti backup'})
      await evidence.getByText(/Percobaan backup terakhir: failed/).waitFor()
      await evidence.getByText('Tercatat',{exact:true}).waitFor()
      await evidence.getByText(/^Berakhir /).waitFor()
      pending=route=>route.fulfill({status:503,json:{}})
      await page.getByRole('button',{name:'Muat ulang',exact:true}).click()
      await evidence.getByText(/Riwayat backup tidak tersedia/).waitFor()
      assert.equal(await evidence.locator('dl').count(),0)
      target='/lab/journal/events'
      const check = async (expected,totp,recoveryCount,status=200)=>{
        pending=route=>route.fulfill({status,json:{data:{totp,recoveryCount,events:[]}}})
        await page.goto(origin+'/shield')
        await page.waitForSelector('.security > .row button:enabled')
        await page.getByText('Keamanan akun · '+expected,{exact:true}).waitFor()
        assert.equal(await page.getByText('Protected',{exact:true}).count(),0)
        assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
      }
      current = false
      await check('Not verified',true,8)
      current = true
      await check('Warning',false,0)
      await check('Warning',true,0)
      await check('Failed',true,8,503)
      await check('Configured',true,8)
      await page.context().setOffline(true)
      await page.getByText('Keamanan akun · Not connected').waitFor()
      await page.context().setOffline(false)
      await page.getByText('Keamanan akun · Not verified').waitFor()
      target='/lab/controls/updates'
      const update={current:'v1.9.0',status:'available',checkedAt:1800000000,
        release:{version:'v1.10.0',notes:'Perbaikan tampilan',manifestSHA256:'a'.repeat(64),expiresAt:1800086400}}
      pending=route=>route.fulfill({json:{data:update}})
      await page.goto(origin+'/')
      await page.getByRole('dialog').waitFor()
      await page.getByRole('button',{name:'Lihat di Settings'}).click()
      await page.getByText('Pengumuman bertanda tangan · v1.10.0').waitFor()
      assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
      pending=route=>route.fulfill({json:{data:{current:update.current,status:'invalid',checkedAt:update.checkedAt}}})
      await page.getByRole('button',{name:'Periksa pembaruan'}).click()
      await page.getByText(/Pengumuman tidak tersedia/).waitFor()
      assert.equal(await page.getByText(/v1.10.0/).count(),0)
      await page.goto(origin+'/',{waitUntil:'networkidle'})
      assert.equal(await page.getByRole('dialog').count(),0)
      console.log(width,'OK')
    }
    assert.deepEqual(errors,[])
  } finally {await browser.close()}
}
run().catch(error=>{console.error(error);process.exitCode=1})
