"use strict";

// Invoked by lan_live.py only. No browser API route is mocked. The simulated
// gateway uses the same outbound TLS protocol as an installed connector.
const assert=require("node:assert/strict");
const crypto=require("node:crypto");
const fs=require("node:fs");
const https=require("node:https");
const path=require("node:path");
const {chromium}=require("playwright");

const port=Number(process.argv[2]);
const origin="https://127.0.0.1:"+port;
const metrics={engine:"chromium",phone:false,desktop:false,readOnly:false,logout:false,
  offline:false,requests:0,external:0,errors:0,save:0,publish:0,undo:0};
let phase="bootstrap";

function fixture(site){
  return {site,version:1,appliedVersion:1,previous:false,canPublish:true,trunkConnected:true,
    ports:[
      {port:"1",active:true,exit:"direct",exits:["direct","example"],services:["portal"],domains:[]},
      {port:"4",active:true,exit:"example",exits:["example","direct"],services:[],domains:["keep.example.org"]}
    ],
    catalog:[{id:"portal",name:"Portal",domains:["portal.example.org"]}],
    extensions:[{id:"team",name:"Demo team",domains:["calendar.example.org","meet.example.org"]}]
  };
}

class Gateway{
  constructor(site,key,ca){
    this.site=site;
    this.key=key;
    this.ca=ca;
    this.view=fixture(site);
    this.previous=null;
    this.running=false;
    this.actions=[];
    this.ids=new Set();
  }
  exchange(result){
    const body=JSON.stringify({schema:1,site:this.site,canWrite:true,result});
    return new Promise((resolve,reject)=>{
      const request=https.request({hostname:"127.0.0.1",port,path:"/link/lan",agent:false,
        method:"POST",minVersion:"TLSv1.3",ca:this.ca,rejectUnauthorized:true,timeout:18000,
        headers:{"Content-Type":"application/json","Content-Length":Buffer.byteLength(body),
          Authorization:"Bearer "+this.key}},response=>{
        const chunks=[];
        response.on("data",buffer=>chunks.push(buffer));
        response.on("error",reject);
        response.on("end",()=>{
          try{
            assert.equal(response.statusCode,200);
            const answer=JSON.parse(Buffer.concat(chunks).toString("utf8"));
            assert.equal(answer.schema,1);
            assert.equal(answer.site,this.site);
            resolve(answer.task);
          }catch(error){reject(error)}
        });
      });
      this.request=request;
      request.on("timeout",()=>request.destroy(new Error("fixture timeout")));
      request.on("error",reject);
      request.end(body);
    });
  }
  perform(task){
    assert(!this.ids.has(task.id));
    assert(task.expires>Math.floor(Date.now()/1000));
    this.ids.add(task.id);
    const {input,action}=task;
    assert.equal(input.site,this.site);
    const view=this.view;
    this.actions.push(action);
    if(action==="state")assert.deepEqual(input,{site:this.site});
    else{
      assert.equal(this.site,"alpha");
      assert.equal(input.version,view.version);
      if(action==="save"){
        assert.deepEqual(Object.keys(input).sort(),["device","port","site","version"]);
        assert.equal(input.port,"4");
        assert.deepEqual(input.device,{exit:"direct",services:["portal"],
          domains:["calendar.example.org","keep.example.org","meet.example.org","private.example.org"]});
        this.previous=structuredClone(view.ports);
        Object.assign(view.ports[1],input.device);
        view.version++;
        view.previous=true;
      }else{
        assert.deepEqual(input,{site:this.site,version:view.version,confirm:true});
        if(action==="publish")view.appliedVersion=view.version;
        else{
          assert.equal(action,"undo");
          assert(this.previous);
          [view.ports,this.previous]=[this.previous,view.ports];
          view.version++;
        }
      }
      metrics[action]++;
    }
    return {id:task.id,status:200,view};
  }
  start(){
    assert(!this.running);
    this.running=true;
    this.task=this.loop().catch(()=>{if(this.running)metrics.errors++});
  }
  async loop(){
    while(this.running){
      const task=await this.exchange();
      if(!this.running)return;
      if(task)assert.equal(await this.exchange(this.perform(task)),undefined);
    }
  }
  async stop(){
    this.running=false;
    this.request?.destroy();
    await this.task;
  }
}

async function checkUI(browser,login,alpha,bravo){
  const context=await browser.newContext({viewport:{width:390,height:844},hasTouch:true,isMobile:true,
    reducedMotion:"reduce",serviceWorkers:"block",acceptDownloads:false});
  const reads=new Set(["/","/nodes","/nodes.css","/console-han.woff2","/nodes.js","/mark.svg","/favicon.ico","/lan","/lan.css",
    "/lan.js","/api/info","/api/session","/api/nodes","/api/lan/sites"]);
  const posts=new Set(["/api/login","/api/logout","/api/lan/state","/api/lan/save","/api/lan/undo","/api/lan/publish"]);
  const actions=[];
  await context.route("**/*",route=>{
    const req=route.request(),url=new URL(req.url());
    const allowed=req.method()==="GET"?reads.has(url.pathname):req.method()==="POST"&&posts.has(url.pathname);
    if(!allowed || url.origin!==origin || url.search || url.hash || url.username || url.password){
      metrics.external++;
      return route.abort();
    }
    if(req.method()==="POST"){
      actions.push(url.pathname);
      if(req.headers().origin!==origin || url.pathname!=="/api/login"&&!req.headers()["x-csrf-token"]){
        metrics.errors++;return route.abort();
      }
    }
    metrics.requests++;
    return route.continue();
  });
  await context.routeWebSocket("**/*",ws=>{metrics.external++;return ws.close()});
  const page=await context.newPage();
  page.on("pageerror",()=>{metrics.errors++});
  page.setDefaultTimeout(11000);
  const el=selector=>page.locator(selector);
  const tap=selector=>el(selector).tap();
  const click=selector=>el(selector).click();
  const text=selector=>el(selector).innerText();
  const idle=()=>el('#workspace[aria-busy="false"]').waitFor({state:"attached"});
  const hit=async(selector,mobile=false)=>{await (mobile?tap(selector):click(selector));await idle()};
  const layout=async()=>{
    const ok=await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1 &&
      [...document.querySelectorAll("dialog[open],.card")].every(x=>x.scrollWidth<=x.clientWidth+1));
    assert(ok);
  };
  phase="phone login";
  await page.goto(origin+"/nodes");
  await el("#login-key").fill(login.key);
  await el("#login-otp").fill(login.otp);
  await tap("#login-submit");
  await el('#workspace[data-role="owner"]').waitFor();
  assert.equal(await el("#lan").getAttribute("href"),"/lan");
  await layout();
  phase="phone gateways";
  await tap("#lan");await idle();
  await el("#site").waitFor();
  assert.equal(await el("#site").inputValue(),"alpha");
  assert.equal(await el("#ports button").count(),2);
  await tap("#language");
  assert.equal(await el("html").getAttribute("lang"),"zh-CN");
  await layout();
  await el("#site").selectOption("bravo");await idle();
  assert(await el("#exit").isDisabled());
  assert(await el("#publish").isDisabled());
  assert.deepEqual(bravo.actions,["state"]);
  metrics.readOnly=true;
  await el("#site").selectOption("alpha");await idle();
  phase="single port draft";
  await tap('[data-port="4"]');
  assert.equal(await el("#exit").inputValue(),"example");
  await el("#exit").selectOption("direct");
  await tap('.toggle[data-id="portal"]');
  await tap('[data-tab="extensions"]');
  await tap('.toggle[data-id="team"]');
  await tap('[data-tab="custom"]');
  await el("#host").fill("PRIVATE.Example.ORG.");
  await tap("#add");
  assert.equal(await text("#host-count"),"5 个独立主机");
  assert(await el("#publish").isDisabled());
  await layout();
  await hit("#save",true);
  assert.equal(alpha.view.version,2);
  assert.equal(alpha.view.appliedVersion,1);
  assert.deepEqual(alpha.view.ports[0],fixture("alpha").ports[0]);
  phase="phone publish";
  await tap("#publish");
  assert.equal(await el("#confirm .summary").count(),2);
  await layout();
  await tap("#cancel");
  assert.equal(metrics.publish,0);
  await tap("#publish");
  await hit("#confirm-action",true);
  assert.equal(alpha.view.appliedVersion,2);
  assert.match(await text("#loaded"),/v2/);
  metrics.phone=true;

  phase="desktop restore";
  await page.setViewportSize({width:1360,height:980});
  await click("#language");
  await layout();
  await click("#undo");
  assert.match(await text("#confirm"),/previous draft/);
  await hit("#confirm-action");
  assert.deepEqual(alpha.view.ports,fixture("alpha").ports);
  assert.equal(alpha.view.version,3);
  assert.equal(alpha.view.appliedVersion,2);
  await click("#publish");
  assert.match(await text("#confirm"),/all ports/);
  await hit("#confirm-action");
  assert.equal(alpha.view.appliedVersion,3);
  assert.match(await text("#loaded"),/v3/);
  metrics.desktop=true;

  phase="disconnected worker";
  await alpha.stop();
  await el("#exit").selectOption("direct");
  const before=alpha.actions.length;
  await hit("#save");
  assert.match(await text("#message"),/not confirmed/);
  assert(await el("#save").isDisabled());
  assert.equal(await el("#exit").inputValue(),"direct");
  alpha.start();
  await hit("#refresh");
  assert.deepEqual(alpha.actions.slice(before),["state"]);
  assert.equal(alpha.view.version,3);
  assert.equal(await el("#exit").inputValue(),"direct");
  assert(await el("#save").isEnabled());
  await click("#discard");await click("#confirm-action");
  assert.equal(await el("#exit").inputValue(),"example");
  assert.equal(actions.filter(x=>x==="/api/lan/save").length,2);
  assert.deepEqual(alpha.actions.filter(x=>x!=="state"),["save","publish","undo","publish"]);
  assert.equal(await page.evaluate(()=>localStorage.length+sessionStorage.length),0);
  metrics.offline=true;

  phase="logout";
  await click("#back");
  await el("#logout").waitFor();
  await click("#logout");
  await el("#signin").waitFor();
  await page.goto(origin+"/lan");
  await el("#signin").waitFor();
  assert.equal(page.url(),origin+"/nodes");
  assert.equal(actions.filter(x=>x==="/api/logout").length,1);
  metrics.logout=true;
  await context.close();
}

async function main(){
  assert(Number.isSafeInteger(port)&&port>=1024&&port<=65535);
  assert(path.basename(process.cwd()).startsWith("pathloom-lan-"));
  const ca=fs.readFileSync("owner/local.pem");
  const certificate=new crypto.X509Certificate(ca);
  const spki=crypto.createHash("sha256").update(certificate.publicKey.export({type:"spki",format:"der"})).digest("base64");
  const input=JSON.parse(fs.readFileSync(0,"utf8"));
  const alpha=new Gateway("alpha",input.sites.alpha,ca),bravo=new Gateway("bravo",input.sites.bravo,ca);
  const args=["--disable-background-networking","--disable-component-update","--disable-sync","--disable-domain-reliability",
    "--disable-default-apps","--no-first-run","--no-proxy-server","--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
    "--ignore-certificate-errors-spki-list="+spki];
  const browser=await chromium.launch({channel:"chrome",headless:true,args});
  try{
    alpha.start();bravo.start();
    await checkUI(browser,input,alpha,bravo);
  }finally{
    await Promise.all([alpha.stop(),bravo.stop()]);
    await browser.close();
  }
  assert.equal(metrics.external+metrics.errors,0);
  console.log(JSON.stringify(metrics));
}
main().catch(error=>{
  const line=error.stack?.match(/lan_live\.cjs:([0-9]+)/)?.[1]||"unknown";
  console.error("LAN fixture failed during "+phase+" at line "+line);
  process.exitCode=1;
});
