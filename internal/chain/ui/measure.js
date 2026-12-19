"use strict";
(async () => {
  const code = location.hash.slice(1);
  history.replaceState(null, "", "/measure");
  const heading=document.getElementById("probe-heading");
  const count=document.getElementById("probe-count");
  const note=document.getElementById("probe-note");
  if (!/^[a-zA-Z0-9_-]{32}$/.test(code)) {
    count.textContent="需要有效链接";
    note.textContent="请让服务器管理员生成一次性链接后再打开。";
    return;
  }
  const request=async (part,data)=>{
    const ctrl=new AbortController();
    const timer=setTimeout(()=>ctrl.abort(),18000);
    try {
      const response=await fetch("/measure/"+part,{
        method:"POST",headers:{"Content-Type":"application/json"},
        body:JSON.stringify(data),cache:"no-store",redirect:"error",
        credentials:"omit",referrerPolicy:"no-referrer",signal:ctrl.signal
      });
      if(!response.ok)throw new Error("refused");
      return await response.arrayBuffer();
    } finally {clearTimeout(timer)}
  };
  try{
    count.textContent="正在接收样本";
    const start=performance.now();
    const payload=await request("sample",{code});
    const elapsed=Math.max(1,Math.round(performance.now()-start));
    if(payload.byteLength!==131072)throw new Error("size");
    const digest=Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256",payload)),n=>n.toString(16).padStart(2,"0")).join("");
    await request("finish",{code,digest,elapsed});
    heading.textContent="完整性校验通过";
    count.textContent=elapsed+" ms";
    note.textContent="已验证 128 KiB。耗时包括 HTTPS 请求和样本接收。结果将在服务器内存中保留 10 分钟。";
  }catch{
    heading.textContent="未完成验证";
    count.textContent="已停止";
    note.textContent="链接可能过期、已使用或连接中断。此页不会自动重试。";
  }
})();
