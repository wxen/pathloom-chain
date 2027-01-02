"use strict";

// Usage: node scripts/capture-mobile.cjs /absolute/new-output
// Same synthetic session, node and LAN response shapes as nodes_ui.cjs and
// lan_ui.cjs. Real UI assets only, read through an offline Playwright context.
// The mock allows GETs and a single read-only LAN state operation. It has no
// login, save, publish, check, export or other write handlers.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const {chromium} = require("playwright");

const output = process.argv[2];
assert(process.argv.length===3 && output && path.isAbsolute(output),"Supply a new absolute output directory.");
const source = path.resolve(__dirname,"../internal/chain/ui");
const origin = "https://studio.example";
const headers = {
  "Cache-Control":"no-store",
  "Referrer-Policy":"no-referrer",
  "Content-Security-Policy":"default-src 'none'; style-src 'self'; img-src 'self' data:; script-src 'self'; connect-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; object-src 'none'"
};
const assets = new Map();
for (const name of ["nodes.html","lan.html","nodes.css","nodes.js","lan.css","lan.js","mark.svg","console-han.woff2"]){
  const suffix = name.split(".").at(-1);
  const contentType = {html:"text/html; charset=utf-8",js:"text/javascript; charset=utf-8",css:"text/css; charset=utf-8",svg:"image/svg+xml",woff2:"font/woff2"}[suffix];
  assets.set("/"+name.replace(/\.html$/,""),{body:fs.readFileSync(path.join(source,name)),contentType});
}
const files = [];
const views = {phone:{width:393,height:852,scale:2},desktop:{width:1400,height:920,scale:1}};

function model(zh) {
  const t=(en,cn)=>zh?cn:en;
  const now=Date.UTC(2026,11,16,14,30)/1000;
  const GiB=1024**3,MiB=1024**2;
  const session={id:"owner",name:t("Demo owner","演示所有者"),role:"owner",csrf:"isolated-demo",canManageAccess:true,lanAvailable:true};
  const policy=(id,name,exit,rules)=>({id,name,plan:{default:exit,rules},previous:true});
  const rule=(kind,value,action)=>({kind,value,action});
  const credential=(id,name,kind,policy,active,used,quota,enabled=true)=>({
    id,name,kind,policy,enabled,quota:quota*GiB,active,used:used*GiB,concurrency:32,
    rateUp:4*MiB,rateDown:16*MiB,expires:0,lastSeen:now-300,created:now-12*86400
  });
  const upstream=(id,label,provider,endpoint,latencyMs)=>({
    id,label,provider,endpoint,latencyMs,transport:"ip",inherited:true,
    configured:true,enabled:true,healthy:true,checked:now-120
  });
  const nodes={
    version:12,now,csrf:session.csrf,endpoint:origin,devicePort:8443,storageReady:true,
    direct:{checked:now-180,latencyMs:14,healthy:true},
    upstreams:[
      upstream("jp-a",t("Osaka","大阪"),"webshare","203.0.113.14:8080",38),
      upstream("jp-b",t("Sendai","仙台"),"proxy-seller","203.0.113.25:8080",52)
    ],
    policies:[
      policy("studio",t("Studio","工作室"),"jp-a",[
        rule("DOMAIN","docs.example.org","direct"),
        rule("DOMAIN-SUFFIX","media.example.org","jp-b"),
        rule("DOMAIN","ads.example.org","deny")
      ]),
      policy("travel",t("Travel","差旅"),"jp-b",[rule("DOMAIN","files.example.org","direct")])
    ],
    credentials:[
      credential("laptop",t("Studio laptop","工作室笔记本"),"device","studio",8,12.5,32),
      credential("phone",t("Mobile phone","随身手机"),"device","travel",3,3,10),
      credential("desktop",t("Home desktop","家庭台式机"),"device","studio",5,7.5,24),
      credential("tablet",t("Guest tablet","访客平板"),"device","studio",0,1,4,false)
    ],
    subscriptions:[],
    events:[{at:now-1800,action:"policy",target:"studio"},{at:now-3600,action:"credential",target:"laptop"}]
  };
  const service=(id,name,...hosts)=>({id,name,domains:hosts.map(host=>host+".example.org")});
  const sites=[
    {id:"home",name:t("Home studio","家庭工作室"),online:true,canWrite:true},
    {id:"office",name:t("Office","办公室"),online:true,canWrite:false}
  ];
  const site={
    site:"home",version:8,appliedVersion:7,canPublish:true,previous:true,trunkConnected:true,
    ports:[
      {port:"3",active:true,exit:"studio",exits:["studio","direct"],services:["files","library","notes","docs"],domains:["call.example.org","chat.example.org","archive.example.org","remote.example.org","relay.example.org"]},
      {port:"8",active:true,exit:"travel",exits:["travel","studio"],services:["calendar","meet","files"],domains:["call.example.org"]},
      {port:"2",active:true,exit:"direct",exits:["direct","travel"],services:["calendar","library"],domains:[]}
    ],
    catalog:[
      service("files",t("Studio files","工作室文件"),"files","sync"),
      service("meet",t("Team meetings","团队会议"),"meet","video"),
      service("library",t("Media library","媒体资料库"),"media"),
      service("calendar",t("Calendar","工作日历"),"calendar"),
      service("notes",t("Project notes","项目笔记"),"notes"),
      service("music",t("Studio radio","工作室电台"),"radio"),
      service("docs",t("Documentation","开发文档"),"docs"),
      service("payments",t("Payments","账单支付"),"pay")
    ],
    extensions:[
      service("communication",t("Collaboration","协作工具"),"call","chat","share"),
      service("remote",t("Remote tools","远程工具"),"remote","relay"),
      service("archive-tools",t("Backups","备份服务"),"backup","storage"),
      service("editing",t("Video editing","视频剪辑"),"editor","timeline"),
      service("design",t("Design tools","设计工具"),"design","draw")
    ]
  };
  return {nodes,session,sites,site};
}

async function capture(browser,size,lang){
  const zh=lang==="zh",fixture=model(zh);
  const {width,height,scale}=views[size];
  const phone=size==="phone";
  const context=await browser.newContext({
    viewport:{width,height},screen:{width,height},deviceScaleFactor:scale,isMobile:phone,hasTouch:phone,
    locale:zh?"zh-CN":"en-US",timezoneId:"UTC",colorScheme:"light",reducedMotion:"reduce",
    serviceWorkers:"block",acceptDownloads:false,offline:true
  });
  const errors=[];
  let signedIn=false;
  try {
    await context.route("**/*",route=>{
      const r=route.request(),u=new URL(r.url());
      const reply=(json,status=200)=>route.fulfill({json,status,headers});
      if(u.origin===origin && !u.username && !u.password && !u.search && !u.hash){
        if(r.method()==="GET"){
          if(assets.has(u.pathname))return route.fulfill({...assets.get(u.pathname),headers});
          if(u.pathname==="/api/info")return reply({role:"hub",requireOTP:true});
          if(u.pathname==="/api/session")return signedIn?reply(fixture.session):reply({error:"Sign in"},401);
          if(signedIn && u.pathname==="/api/nodes")return reply(fixture.nodes);
          if(signedIn && u.pathname==="/api/lan/sites")return reply({sites:fixture.sites});
        }
        if(signedIn && r.method()==="POST" && u.pathname==="/api/lan/state" &&
            r.headers().origin===origin && r.headers()["x-csrf-token"]===fixture.session.csrf &&
            r.postData()===JSON.stringify({site:"home"}))return reply(fixture.site);
      }
      errors.push("unexpected request");
      return route.abort();
    });
    await context.routeWebSocket("**/*",ws=>{errors.push("unexpected socket");return ws.close();});
    const page=await context.newPage();
    page.setDefaultTimeout(6000);
    page.on("pageerror",()=>errors.push("script failed"));
    page.on("console",m=>{
      if(m.type()==="error" && !m.text().includes("401 (Unauthorized)"))errors.push("console error");
    });
    const l=selector=>page.locator(selector);
    const nodeReady=()=>l('body:not([aria-busy])').waitFor({state:"attached"});
    const nodeAction=async name=>{
      await l('#workspace [data-action="'+name+'"]').first().click();
      await nodeReady();
    };
    const scroll=(selector,offset=12)=>l(selector).first().evaluate((node,pad)=>{
      window.scrollTo(0,window.scrollY+node.getBoundingClientRect().top-pad);
    },offset);
    async function shot(screen){
      await page.mouse.move(1,1);
      await page.evaluate(()=>document.fonts.ready);
      await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
      const problems=await page.evaluate(()=>{
        const issues=[];
        if(navigator.onLine || localStorage.length || sessionStorage.length)issues.push("isolation");
        if(document.documentElement.scrollWidth>innerWidth+1)issues.push("viewport");
        if(document.querySelector('.problem,#stale:not([hidden]),#toast:not([hidden]),#error:not([hidden])'))issues.push("alert");
        if(/\b(?:undefined|NaN|Invalid Date)\b/.test(document.body.innerText))issues.push("missing data");
        if(document.querySelector('input[type="password"]')?.value || document.querySelector("#login-otp")?.value)issues.push("form");
        for(const el of document.querySelectorAll(".card,button,.identity,.record,.tools,.name,.host,.buttons,dialog[open],#ports,#rules")){
          const box=el.getBoundingClientRect();
          if(box.width && box.height && (box.left < -1 || box.right>innerWidth+1 || el.scrollWidth>el.clientWidth+2))issues.push(el.id||el.className);
        }
        for(const modal of document.querySelectorAll("dialog[open]"))if(modal.scrollHeight>modal.clientHeight+1)issues.push("dialog height");
        return issues;
      });
      const filename=[screen,size,lang].join("-")+".png";
      assert.deepEqual(problems,[],filename+" "+problems.join(", "));
      assert.deepEqual(errors,[],filename+" "+errors.join(", "));
      assert.equal(await l("html").getAttribute("lang"),zh?"zh-CN":"en");
      const bytes=await page.screenshot({type:"png",animations:"disabled",caret:"hide",scale:"device"});
      assert.equal(bytes.readUInt32BE(16),width*scale);
      assert.equal(bytes.readUInt32BE(20),height*scale);
      fs.writeFileSync(path.join(output,filename),bytes,{flag:"wx",mode:0o600});
      files.push(filename);
    }

    await page.goto(origin+"/nodes");
    await l("#signin").waitFor();
    await nodeReady();
    if(zh)await l("#signin [data-action=language]").click();
    await l("#login-title").click();
    await shot("login");

    // A fresh GET uses the synthetic owner view. No sign-in is submitted.
    signedIn=true;
    await page.reload();
    await l("#workspace").waitFor();
    await nodeReady();
    if(zh)await nodeAction("language");
    await l(".stat").first().waitFor();
    await shot("overview");
    await nodeAction("to-credentials");
    assert.equal(await l(".credential").count(),4);
    if(phone){
      await l("#filter-policy").selectOption("travel");
      assert.equal(await l(".credential").count(),1);
      await l("#title").click();
    }
    await shot("credentials");
    await nodeAction("to-policies");
    await nodeAction("edit-policy");
    await page.waitForFunction(()=>document.querySelectorAll("#wires path").length===4);
    await l('[data-action="select-condition"][data-id="1"]').click();
    await page.waitForFunction(()=>document.querySelectorAll("#wires path").length===4);
    if(phone)await scroll(".editor");
    await shot("policy");

    await page.goto(origin+"/lan");
    await l('#workspace[aria-busy="false"] #site').waitFor();
    if(zh)await l("#language").click();
    assert.equal(await l("#site").inputValue(),"home");
    assert.equal(await l("#ports .port").count(),3);
    assert(await l("#publish").isEnabled());
    await shot("lan");
    // The review dialog is the only action. No confirmation is submitted.
    await l("#publish").click();
    await l("#confirm[open]").waitFor();
    await shot("lan-review");
    await l("#cancel").click();
    if(phone){
      await l('[data-tab="extensions"]').click();
      await l('[data-id="communication"] summary').click();
      await scroll("#rules");
      await shot("lan-rules");
      // Show the browser-only comparison before a save. The demo has no write handler.
      await l('[data-host="chat.example.org"]').uncheck();
      await l('.toggle[data-id="editing"]').click();
      await l("#exit").selectOption("direct");
      await l("#changes summary").click();
      assert(await l("#save").isEnabled());
      await scroll(".side");
      await shot("lan-edit");
    }
    assert.deepEqual(errors,[]);
  }finally{await context.close();}
}

async function main(){
  fs.mkdirSync(output,{mode:0o700});
  const browser=await chromium.launch({channel:"chrome",headless:true,args:[
    "--disable-background-networking","--disable-sync","--disable-extensions","--disable-component-update",
    "--no-first-run","--no-proxy-server","--host-resolver-rules=MAP * ~NOTFOUND"
  ]});
  try{
    for(const lang of ["en","zh"])for(const size of Object.keys(views))await capture(browser,size,lang);
    console.log(JSON.stringify({files,views,synthetic:true,external:0,writes:0}));
  }finally{await browser.close();}
}
main().catch(e=>{console.error(e.message);process.exitCode=1;});
