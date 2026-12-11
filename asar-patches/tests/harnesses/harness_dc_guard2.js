"use strict";
let pngExists=true, ajData=null; const hashes={"src0.png":"aaa","src1.png":"bbb"};
const u={v:(p)=>hashes[p]};
const n={JoinPath:(...a)=>a.join("/"), ExistsSync:(p)=>p.endsWith("merged_image.png")?pngExists:(p.endsWith("atlas.json")?ajData!==null:true), StatSync:(p)=>({mtimeMs:999999}), ReadFileSync:(p,enc)=>ajData};
function Dtest(e,i){ try{const __png=n.JoinPath(e,"merged_image.png"),__aj=n.JoinPath(e,"atlas.json");if(n.ExistsSync(__png)&&n.ExistsSync(__aj)){const __ps=n.StatSync(__png);const __ao=JSON.parse(n.ReadFileSync(__aj,"utf8"));const __map={};for(const __si of __ao.spriteInfos||[])__map[__si.fileId]=__si;let __ok=((__ao.spriteInfos||[]).length===(i.imageInfos||[]).length);if(__ok)for(const __s of i.imageInfos||[]){const __ss=n.StatSync(__s.path),__os=__map[__s.fileId];if(!__ss||(0,u.v)(__s.path)!==__os.md5Info||!__os||__os.x!==__s.x||__os.y!==__s.y||__os.width!==__s.width||__os.height!==__s.height){__ok=false;break}}if(__ok)return n.ExistsSync(__png)}}catch(_){} return "full-work"; }
const infos=[{fileId:"f0",path:"src0.png",x:0,y:0,width:10,height:10},{fileId:"f1",path:"src1.png",x:12,y:0,width:10,height:10}];
function aj(list){ return JSON.stringify({spriteInfos:list}); }
ajData=aj([{fileId:"f0",x:0,y:0,width:10,height:10,md5Info:"aaa"},{fileId:"f1",x:12,y:0,width:10,height:10,md5Info:"bbb"}]);
console.log("E1 content-same-despite-mtime skip="+(Dtest("/dir",{imageInfos:infos})===true));
hashes["src0.png"]="zzz"; console.log("E2 content-changed full="+(Dtest("/dir",{imageInfos:infos})==="full-work")); hashes["src0.png"]="aaa";
ajData=aj([{fileId:"f0",x:5,y:0,width:10,height:10,md5Info:"aaa"},{fileId:"f1",x:12,y:0,width:10,height:10,md5Info:"bbb"}]); console.log("E3 layout-mismatch full="+(Dtest("/dir",{imageInfos:infos})==="full-work"));
ajData=aj([{fileId:"f0",x:0,y:0,width:10,height:10},{fileId:"f1",x:12,y:0,width:10,height:10}]); console.log("E4 no-md5Info full="+(Dtest("/dir",{imageInfos:infos})==="full-work"));
console.log("HARNESS-E DONE");