import {build} from 'esbuild';
import {readFile,writeFile,readdir,mkdir} from 'node:fs/promises';
import {join} from 'node:path';
const result=await build({entryPoints:['app.js'],bundle:true,format:'esm',target:['es2022'],minify:true,legalComments:'inline',write:false,outdir:'../internal/webui/assets',entryNames:'app'});
const check=process.argv.includes('--check');
for(const output of result.outputFiles){
 if(check){if(!Buffer.from(await readFile(output.path)).equals(output.contents))throw Error('Generated asset is stale: '+output.path);}
 else await writeFile(output.path,output.contents);
}
const lock=JSON.parse(await readFile('package-lock.json','utf8'));
let notices='Third-party browser runtime notices\n\n';
for(const [path,entry] of Object.entries(lock.packages).sort()){
 if(!path || entry.dev)continue;
 const names=await readdir(path);
 const license=names.find(name=>/^licen[cs]e(\.md|\.txt)?$/i.test(name));
 if(!license)throw Error('Missing runtime license: '+path);
 notices+=`${path.replace('node_modules/','')} ${entry.version}\n${await readFile(join(path,license),'utf8')}\n\n`;
}
const noticePath='../internal/webui/assets/THIRD_PARTY_NOTICES.txt';
if(check){if(await readFile(noticePath,'utf8')!==notices)throw Error('Stale notices');}
else await writeFile(noticePath,notices);
