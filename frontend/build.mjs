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

// Verify the separately loaded, sandboxed browser distribution, including its MIT notice.
const {createHash}=await import('node:crypto');
const {gunzipSync}=await import('node:zlib');
for(const [file,expected] of [
 ['mermaid.min.js.gz','217b66ef4279c33c141b4afe22effad10a91c02558dc70917be2c0981e78ed87'],
 ['mermaid.LICENSE.txt','ec9fb67dcb25eccc416ed56e1aab819222c805a2a4bfe4cb19e7556bf2ffde80'],
]){
 const bytes=await readFile(join('../internal/webui/assets',file));
 const data=file.endsWith('.gz')?gunzipSync(bytes):bytes;
 if(/<\/script/i.test(data.toString()))throw Error('Unexpected script terminator: '+file);
 if(createHash('sha256').update(data).digest('hex')!==expected)throw Error('Unexpected Mermaid 11.14.0 asset: '+file);
}
