// Verifies: J-17@1/AC-18, J-17@1/AC-19, J-17@1/AC-20, INC-0002/AC-03.
// This fixture keeps the prompt open until it receives a correlated form response.
import {createInterface} from 'node:readline';
const send=message=>console.log(JSON.stringify({jsonrpc:'2.0',...message}));
const sessionId='local-question';
const update=payload=>send({method:'session/update',params:{sessionId,update:payload}});
let turn;
for await(const line of createInterface({input:process.stdin})){
 const {id,method,params,result}=JSON.parse(line);
 if(method==='initialize'){
  if(!process.argv.includes('--probe') && !params.clientCapabilities?.elicitation?.form)process.exit(1);
  send({id,result:{protocolVersion:1,agentCapabilities:{}}});
 }else if(method==='session/new'){
  send({id,result:{sessionId}});
 }else if(method==='session/prompt'){
  turn=id;
  update({sessionUpdate:'plan',entries:[{content:'Select a destination',priority:'high',status:'in_progress'}]});
  update({sessionUpdate:'tool_call',toolCallId:'route',title:'Route options',status:'pending'});
  send({id:'destination',method:'elicitation/create',params:{
   mode:'form',sessionId,message:'Choose your trip',
   requestedSchema:{type:'object',properties:{
    city:{type:'string',title:'Destination',minLength:2},
    transport:{type:'string',title:'Transport',enum:['Rail','Air']}
   },required:['city','transport']}
  }});
 }else if(method==='session/cancel')break;
 else if(id==='destination'&&result){
  const text=result.action==='accept'?result.content.city+' by '+result.content.transport:result.action;
  update({sessionUpdate:'agent_message_chunk',content:{type:'text',text}});
  send({id:turn,result:{stopReason:'end_turn'}});
 }else process.exit(2);
}
