const assert = require('node:assert/strict')
const path = require('node:path')
const {chromium} = require('playwright')
const catalog = require('../../backend/internal/modules/applications/catalog.json')
const dist = path.resolve(__dirname,'../../backend/internal/platform/assets/dist')
const origin = 'https://homelabs.home.arpa:8443'
const app = 'https://adminer.home.arpa/'
const snapshot = 'a'.repeat(26)

async function scenario(browser,width) {
  const context = await browser.newContext({viewport:{width,height:780}})
  const page = await context.newPage()
  page.setDefaultTimeout(8000)
  const errors = []
  const steps = []
  const mark = name=>steps.push(name)
  let active = false
  let latest = null
  let installed = []
  let backups = []
  const job = {id:snapshot,operation:'backup',source:'notes',state:'success',repository:'safe',snapshot,
    started:1800000000,evidence:{version:'v1',sha256:'b'.repeat(64),bytes:9000,lockedUntil:1802592000}}
  page.on('pageerror',e=>errors.push(e.message))
  await page.addInitScript(()=>{
    window.EventSource = class extends EventTarget {
      constructor(url){
        super()
        if (url.includes('/runs/')) window.deployStream = this
      }
      close(){}
    }
  })
  await context.route('**/*',async route=>{
    const req = route.request()
    if(req.url()===app){
      mark('visit')
      return route.fulfill({contentType:'text/html',body:'<h1>Adminer fixture</h1>'})
    }
    const url = new URL(req.url())
    if(url.origin!==origin) return route.abort()
    const key = url.pathname
    if(!key.startsWith('/lab/'))return route.fulfill({path:path.join(dist,key.startsWith('/assets/')?key:'index.html')})
    const response = data=>route.fulfill({json:{data},headers:{'X-CSRF-Token':'fixture'}})
    if(key==='/lab/access/setup')return response({required:false})
    if(key==='/lab/access/login'){mark('login');return response({mfaRequired:true})}
    if(key==='/lab/access/mfa/verify'){mark('mfa');active=true;return response({})}
    if(!active)return route.fulfill({status:401,json:{error:{}}})
    if(req.method()!=='GET')assert.equal(req.headers()['x-csrf-token'],'fixture')
    if(key==='/lab/access/logout'){mark('logout');active=false;return response({})}
    if(key==='/lab/build/runs'){
      const {action,draft} = req.postDataJSON()
      assert.equal(action,'install')
      assert.equal(draft.image,'docker.io/library/adminer')
      assert.equal(draft.ports[0].host,18080)
      assert(req.headers()['idempotency-key'])
      installed=[{draft,revision:'A'.repeat(26),status:'online',url:app}]
      latest={id:'demo',state:'queued',sequence:1,progress:0}
      mark('deploy')
      return response(latest)
    }
    if(key.endsWith('/preview')){
      mark('file')
      return route.fulfill({contentType:'text/plain',body:'fixture contents'})
    }
    if(key.endsWith('/query')){
      mark('database')
      return response({rows:[{k:'test',v:'before-recovery'}]})
    }
    if(key==='/lab/archive/runs'){
      assert(req.headers()['idempotency-key'])
      assert.equal(req.postDataJSON().repository,'safe')
      mark('backup')
      backups=[{...job,id:'c'.repeat(26),operation:'stage',snapshot:'d'.repeat(26)},job]
      return response(job)
    }
    if(key==='/lab/access/reauth'){mark('reauth');return response({})}
    if(key==='/lab/archive/restore-runs'){
      const body = req.postDataJSON()
      assert(req.headers()['idempotency-key'])
      assert.equal(body.snapshot,snapshot)
      if(body.phase==='stage')assert.deepEqual(body,{phase:'stage',snapshot,ticket:'approval',confirm:snapshot,local:false})
      mark(body.phase)
      if(body.phase==='stage')backups.unshift({...job,id:'e'.repeat(26),operation:'stage',started:job.started+60})
      return response({...job,operation:body.phase,ticket:body.phase==='review'?'approval':undefined})
    }
    const data = {
      '/lab/access/me':{username:'owner',role:'administrator'},
      '/lab/controls/updates':{current:'(devel)',status:'unconfigured',checkedAt:1800000000},
      '/lab/kits/catalog':catalog,
      '/lab/kits/installed':{items:installed,latest,available:true},
      '/lab/build/port-suggestions':{valid:true,issues:[],conflicts:[]},
      '/lab/bench/online-kits':[],
      '/lab/shelves/volumes':[{uuid:'abcd',kind:'USB',status:'mounted',health:'unknown',filesystem:'ext4',browse:true,download:true,capacity:9000000000}],
      '/lab/shelves/abcd/entries':{items:req.headers()['x-hl-folder']==='Documents'
        ? ['notes.txt','Archives','Photos','Projects','Reports','Templates','Work'].map((name,index)=>({
            name,size:index?0:16,directory:index!==0,modified:'2026-12-27T00:00:00Z'
          }))
        : [{name:'Documents',size:0,directory:true,modified:new Date().toISOString()}]},
      '/lab/vaults/connections':[{id:'sqlite-demo',engine:'sqlite',registered:true}],
      '/lab/vaults/sqlite-demo/objects':{objects:['notes']},
      '/lab/vaults/sqlite-demo/catalog':{database:'notes.db',workspaces:[{name:'notes',database:'notes.db',snapshot:true}]},
      '/lab/archive/repositories':[{id:'safe',registered:true,checkedAt:1800000000,minimumDays:30}],
      '/lab/archive/schedules':[{repository:'safe',source:'notes',paused:true,period:'daily',zone:'UTC',hour:1,days:30,rpoHours:24,rtoHours:1}],
      '/lab/archive/guard':[],
      '/lab/archive/snapshots':backups,
      ['/lab/archive/snapshots/'+snapshot]:job
    }[key]
    if(data===undefined)errors.push(key)
    return response(data)
  })
  const click = name=>page.getByRole('button',{name,exact:true}).click()
  async function go(target){
    await page.locator('[aria-controls=menu]').click()
    await page.locator(`#menu a[href="${target}"]`).click()
  }
  await page.goto(origin+'/access')
  await page.fill('[name=username]','owner')
  await page.fill('[name=password]','fixture-password')
  await page.click('fieldset > button:first-of-type')
  await page.fill('[name=code]','123456')
  await page.click('fieldset > button:first-of-type')
  await page.click('.shortcuts a[href="/kits"]')
  const logos = page.locator('.catalog summary img')
  await logos.last().waitFor()
  const sources = await logos.evaluateAll(nodes=>Promise.all(nodes.map(async image=>{
    await image.decode()
    return image.currentSrc
  })))
  assert.equal(sources.length,catalog.length)
  assert.equal(new Set(sources).size,catalog.length)
  assert.equal(await page.locator('.catalog .groups section').count(),new Set(catalog.map(item=>item.category)).size)
  await page.locator('.catalog summary').first().click()
  await page.getByRole('dialog',{name:catalog[0].name}).waitFor()
  await page.keyboard.press('Escape')
  await page.locator('.catalog dialog').waitFor({state:'hidden'})
  await page.getByLabel('Cari aplikasi').fill('adminer')
  await page.click('.catalog summary')
  await click('Edit template')
  await click('Tambah port')
  await page.getByLabel('Host',{exact:true}).fill('18080')
  await page.getByLabel('Container',{exact:true}).fill('8080')
  await click('Validasi draf')
  await click('Deploy adminer')
  await page.waitForSelector('aside.expanded')
  latest={...latest,sequence:2,state:'success',progress:100}
  await page.evaluate(job=>window.deployStream.dispatchEvent(new MessageEvent('job.status',{
    data:JSON.stringify({id:2,jobId:job.id,timestamp:new Date().toISOString(),payload:job})
  })),latest)
  await click('Tutup')
  await click('Kembali ke katalog')
  const [visit] = await Promise.all([page.waitForEvent('popup'),page.getByText('Visit',{exact:true}).click()])
  await visit.waitForSelector('h1')
  await visit.close()
  await go('/shelves')
  await click('Buka')
  await page.locator('.name:text("Documents")').press('Enter')
  await click('Daftar')
  const file = page.locator('.name:text("notes.txt")')
  await file.press('Enter')
  await page.waitForSelector('.detail:focus')
  await page.keyboard.press('Escape')
  await page.waitForSelector('.name:focus')
  await click('Kembali')
  await page.waitForSelector('.name:text("Documents")')
  await click('Maju')
  await click('Kisi')
  await file.click()
  if(process.env.HL_VISUAL_DIR){
    await page.waitForSelector('.detail:focus')
    const folder = path.resolve(process.env.HL_VISUAL_DIR,String(width))
    await page.screenshot({path:path.join(folder,'storage-folder.png'),animations:'disabled'})
  }
  await click('Pratinjau')
  await page.waitForSelector('pre:has-text("fixture contents")')
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
  await go('/vaults')
  await click('Lihat objek')
  await page.locator('select[aria-label=Target]').selectOption('notes')
  await click('Baca records')
  await page.waitForSelector('pre:has-text("before-recovery")')
  await go('/archive')
  for(const name of ['Schedules','Destinations','Activity','Guard','Backups']){
    const tab = page.getByRole('button',{name,exact:true})
    await tab.click()
    assert.equal(await tab.getAttribute('aria-pressed'),'true')
  }
  await page.getByLabel('Ketik safe untuk mengunggah').fill('safe')
  await click('Backup sekarang')
  const evidence = page.getByRole('region',{name:'Bukti backup'})
  await evidence.getByText('Belum terkonfirmasi').waitFor()
  await evidence.getByText('Belum tercatat').waitFor()
  await page.click('.snapshot')
  await click('Verifikasi snapshot')
  await page.waitForSelector('text=Verifikasi untuk restore')
  assert(await page.getByRole('button',{name:'Restore ke staging'}).isDisabled())
  await page.fill('[name=password]','fixture-password')
  await page.fill('[name=code]','654321')
  await click('Verifikasi')
  await page.getByLabel('Ketik ID snapshot').fill(snapshot)
  await click('Restore ke staging')
  await page.waitForSelector('text=Salinan staging siap')
  await evidence.getByText(/Berhasil · mulai/).waitFor()
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
  await click('Kunci dan keluar')
  await page.waitForSelector('.login input')
  assert.equal(active,false)
  assert.deepEqual(errors,[])
  assert.deepEqual(steps,['login','mfa','deploy','visit','file','database','backup','review','reauth','stage','logout'])
  console.log(width,steps.join(' → '))
  await context.close()
}

async function run(){
  const executablePath = process.env.HL_CHROMIUM
  const browser = await chromium.launch({executablePath})
  try {
    for(const width of [1366,768,390,320])await scenario(browser,width)
  } finally {await browser.close()}
}
run().catch(error=>{console.error(error);process.exitCode=1})
