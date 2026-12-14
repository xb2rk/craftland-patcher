"use strict";
const fs=require("fs"),path=require("path"),crypto=require("crypto");
const {instrument}=require("./profile_editor_wasm");
const sourceHash="6a479eef77eed5207aceb42c02a3d3bbe25c5ed74b746fea3f7089ef8320c68e";
const targets={
  203839:"vmResume",204001:"vmCall",203966:"vmNative",203645:"delayTasks",
  203564:"awake",203698:"instantiate",203697:"instantiateArch",
  147237:"receive",147223:"sync",201018:"postAdd",201020:"entityCreated",
  201021:"propertyChanged",201022:"applyArch",201025:"addProperty",
  230375:"addHud",230377:"addHudWidget",96029:"rebuildHud",122428:"rebuildWidget",
  226708:"createWidget",122422:"addChild",230462:"findWidget",
  96548:"spriteChanged",96563:"atlasChanged",123712:"requestSprite",
  123705:"delayedSprite",123703:"spriteCallback",123710:"atlasLoaded",
  123676:"applySprite",12319:"setAtlas",12322:"setSprite",
  95591:"profileBind",95574:"profileData",95576:"profileRefresh",
  95582:"profileChanged",95347:"headChanged",145931:"headPic",
  1289:"gcStep",1292:"gcFinish",1308:"gcOrExpand",282956:"managedCollect",
  10024:"forceCanvas",256506:"layoutRebuild",
  51044:"buildTree",51046:"redirect",51099:"cloneEntity",51100:"cloneHud",
  51101:"cloneWidget",51189:"cloneApi",51191:"cloneInternal",201039:"cloneData",
  94980:"dynamicWidget",95509:"dynamicPanel",95523:"panelData",
  96161:"emptyData",96543:"imageData",96614:"labelData",96646:"layoutData",
  122138:"textureData",122411:"baseData",122468:"buttonData",
  226610:"setClient",284265:"newObject",284359:"unityClone",284364:"unityCloneParent",
  51204:"client",51205:"clientV2",51043:"createHud",51115:"createByAsset",
  51103:"fromAsset",51072:"widget",51093:"dynamic",51074:"layout",
  51075:"image",51076:"label",51077:"button",51079:"panel",
  94967:"bindWidget",95498:"bindPanel",11974:"text",
  284923:"lateUpdate",284940:"drawCalls",284939:"geometry",285031:"onInit",
  284787:"atlas",10026:"willRender"
};
if(require.main===module){
 const studio=process.env.CRAFTLAND_STUDIO_DIR||path.join(process.env.LOCALAPPDATA,"Programs/Craftland Studio");
 const input=path.join(studio,"resources/LocalData/GameApp/Build/GameApp.wasm");
 const dst=path.resolve(__dirname,"../out-spec2/GameApp.fc-u11.wasm");
 const out=instrument(fs.readFileSync(input),sourceHash,targets,true,true);
 fs.mkdirSync(path.dirname(dst),{recursive:true});
 fs.writeFileSync(dst,out);
 console.log(dst,crypto.createHash("sha256").update(out).digest("hex"));
}
module.exports={sourceHash,targets};
