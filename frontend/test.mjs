import {spawnSync} from 'node:child_process';
import {mkdtempSync,rmSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
const directory=mkdtempSync(join(tmpdir(),'smalltalk-ai-browser-'));
try {
 const binary=process.env.STAI_BINARY || join(directory,process.platform==='win32'?'stai.exe':'stai');
 if(!process.env.STAI_BINARY){const built=spawnSync('go',['build','-o',binary,'./cmd/stai'],{cwd:'..',stdio:'inherit'});if(built.status!==0)process.exitCode=built.status ?? 1;}
 if(!process.exitCode){const result=spawnSync(process.execPath,['node_modules/@playwright/test/cli.js','test',...process.argv.slice(2)],{stdio:'inherit',env:{...process.env,STAI_BINARY:binary}});process.exitCode=result.status ?? 1;}
}finally{rmSync(directory,{recursive:true,force:true});}
