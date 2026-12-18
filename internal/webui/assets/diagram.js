// The sandbox receives one source and never exposes a live SVG or its links.
addEventListener('message',async event=>{
 if(event.source!==parent || typeof event.data!=='string')return;
 const target=document.querySelector('main');
 try{
  if(/%%\{|^---|\b(?:click|href|url|image|icon|linkStyle)\b|[<>](?![-=])|:\/\//im.test(event.data.replace(/[-=]+>/g,'')))throw Error();
  mermaid.initialize({startOnLoad:false,securityLevel:'strict',htmlLabels:false,maxEdges:150,maxTextSize:16384});
  const {svg}=await mermaid.render('diagram',event.data);
  const img=new Image();
  img.alt='Rendered diagram';
  img.style.width='100%';
  img.src='data:image/svg+xml;charset=utf-8,'+encodeURIComponent(svg);
  target.replaceChildren(img);
 }catch{document.body.replaceChildren('Diagram unavailable. Check the source.')}
},{once:true});
