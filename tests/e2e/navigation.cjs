const assert = require('node:assert/strict')
const path = require('node:path')
const { chromium } = require('playwright')
const dist = path.resolve(__dirname, '../../backend/internal/platform/assets/dist')
const origin = 'https://homelabs.home.arpa:8443'
const catalog = require('../../backend/internal/modules/applications/catalog.json')
const sample = {at:'2026-12-27T00:00:00Z',cpu:24,ram:{used:48,total:100},storage:{used:68,total:100}}
const fixture = {
  '/lab/kits/catalog':catalog,
  '/lab/bench/online-kits':[],
  '/lab/shelves/volumes':['SSD','USB'].map((kind,i)=>({uuid:`disk-${i}`,kind,filesystem:'ext4',capacity:1e10,used:4e9,total:1e10,status:'mounted',browse:true,health:'unknown'})),
  '/lab/vitals/history':[sample],
  '/lab/capsules':['notes','demo','test'].map((name,i)=>({draft:{name,image:'docker.io/library/adminer'},revision:String(i).repeat(26),status:i?'online':'stopped'})),
  '/lab/vaults/connections':['mariadb','postgresql','redis','sqlite'].map(engine=>({engine,id:engine+'-lab',registered:true})),
  '/lab/archive/repositories':[{id:'safe',minimumDays:30,registered:true,checkedAt:1800000000}],
  '/lab/archive/schedules':[], '/lab/archive/snapshots':[], '/lab/archive/guard':[],
  '/lab/console/targets':[{name:'demo',running:true,path:'/data',revision:'A'.repeat(26)}],
  '/lab/passes':[{id:'one',current:true,createdAt:sample.at,idleAt:sample.at}],
  '/lab/journal/events':{totp:true,recoveryCount:8,events:[]},
  '/lab/links/status':{ports:[18080],available:true,origin,access:'loopback'},
  '/lab/links/interfaces':{name:'auto',active:true,revision:1,items:[{name:'eth0',up:true,addresses:['10.0.0.5/24']}]},
  '/lab/controls':{hostname:'lab',version:'(devel)',debug:false,devLab:false,preferences:{alias:'lab',timezone:'UTC',locale:'id-ID',revision:1}}
}
const previews = {'/':'home','/access':'login','/kits':'apps','/shelves':'storage','/capsules':'container','/vaults':'database','/archive':'backup','/vitals':'monitor','/links':'network','/console':'terminal','/shield':'security','/controls':'settings'}

async function run() {
  const binary = process.env.HL_CHROMIUM
  const browser = await chromium.launch(binary ? { executablePath:binary } : {})
  try {
    const page = await browser.newPage()
    const reference = process.env.HL_VISUAL_DIR ? await browser.newPage() : null
    if (reference) await reference.route('**/*',route=>route.request().isNavigationRequest()
      ? route.fulfill({path:path.resolve(__dirname,'../../frontend/design/final.html')})
      : route.abort())
    async function compare(target,width){
      if (!reference) return
      const name = previews[target]
      const folder = path.resolve(process.env.HL_VISUAL_DIR,String(width))
      if(target!=='/access'){
        await page.screenshot({path:path.join(folder,`${name}-unavailable.png`),animations:'disabled'})
        populated = true
        await page.reload({waitUntil:'networkidle'})
        await page.waitForSelector('#content')
        assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),`populated ${width} ${target}`)
        populated = false
      }
      await reference.setViewportSize(page.viewportSize())
      await reference.goto(`${origin}/?preview=${name}`)
      await reference.waitForLoadState('networkidle')
      for(const [label,view] of [['design',reference],['panel',page]]){
        await view.screenshot({path:path.join(folder,`${name}-${label}.png`),animations:'disabled'})
      }
    }
    page.setDefaultTimeout(5000)
    const errors = []
    page.on('pageerror',error=>errors.push(error.message))
    await page.addInitScript(()=>{
      window.EventSource = class extends EventTarget {
        constructor(url) {
          super()
          if (url.includes('/runs/')) window.job = this
          else queueMicrotask(()=>this.onopen?.())
        }
        close() {}
      }
    })
    let latest = null
    let populated = false
    await page.route('**/*',route=>{
      const {pathname,origin:host} = new URL(route.request().url())
      assert.equal(host,origin)
      if (!pathname.startsWith('/lab/')) {
        return route.fulfill({path:path.join(dist,pathname.startsWith('/assets/')?pathname:'index.html')})
      }
      const data = {
        '/lab/access/me':{username:'owner',role:'administrator'},
        '/lab/access/setup':{required:false},
        '/lab/kits/installed':{items:[],available:false,latest}
      }[pathname] ?? (populated ? fixture[pathname] : undefined)
      return route.fulfill({status:data ? 200 : 503,json:{data}})
    })
    for (const width of [1366,768,390,320]) {
      latest = null
      await page.setViewportSize({width,height:720})
      await page.goto(origin+'/access')
      await page.waitForSelector('.login input')
      await compare('/access',width)
      await page.goto(origin+'/')
      const menu = page.locator('button[aria-controls=menu]')
      await page.waitForSelector('#content')
      await page.keyboard.press('Tab')
      assert(await page.locator('.skip:focus').count())
      await page.keyboard.press('Enter')
      assert(await page.locator('#content:focus').count())
      await menu.press('ArrowUp')
      assert.equal(await page.locator('#menu a:focus').getAttribute('href'),'/controls')
      await page.keyboard.press('Escape')
      assert(await menu.evaluate(el=>document.activeElement===el))
      const pages = await page.locator('#menu a').evaluateAll(nodes=>nodes.map(a=>a.pathname))
      assert.equal(pages.length,11)
      for (const target of [...pages.slice(1),'/']) {
        await menu.press('Enter')
        await page.locator(`#menu a[href="${target}"]`).press('Enter')
        await page.waitForURL(origin+target)
        await page.waitForSelector('#content:focus')
        await page.waitForLoadState('networkidle')
        assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),`${width} ${target}`)
        assert(await page.locator('main').innerText(),target)
        await compare(target,width)
      }
      latest = {id:'demo',state:'running',progress:45,sequence:2}
      await page.reload()
      const toggle = page.locator('aside[aria-label="Konsol deploy"] button').first()
      await toggle.press('Enter')
      await page.evaluate(()=>window.job.onerror())
      await page.getByText('Sambungkan ulang').click()
      await page.evaluate(()=>{
        const data = JSON.stringify({id:3,jobId:'demo',timestamp:new Date().toISOString(),payload:{state:'running',progress:65}})
        window.job.dispatchEvent(new MessageEvent('reset',{data}))
      })
      await page.waitForSelector('[role=log]:has-text("Container dibuat")')
      await page.locator('[role=log]').press('Escape')
      assert.equal(await toggle.getAttribute('aria-expanded'),'false')
      await toggle.press('Enter')
      assert.match(await page.locator('[role=log]').innerText(),/Container dibuat/)
      assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
      console.log(width,'OK')
    }
    assert.deepEqual(errors,[])
  } finally { await browser.close() }
}
run().catch(error=>{console.error(error);process.exitCode=1})
