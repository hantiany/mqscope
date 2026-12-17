export interface Entry {
  kind: 'message' | 'route' | 'status'
  topic?:string; at:number; id?:string; tag?:string; keys?:string; body?:string
  attempt?:number; born?:number; truncated?:boolean
  state?:string; detail?:string; routes?:number; delta?:number
}

export const demoTopics = ['orders.created','payments.settled','orders.notifications']

export function demoEntry(i:number, at:number): Entry {
  const index = [0,1,2,0,1,0,2,0,1,2][i%10]
  const key='ORD-'+(20840+Math.floor(i/10)*4+[0,0,0,1,1,2,1,3,3,3][i%10])
  const type=demoTopics[index]
  const data = index===0 ? {items:1+i%3,channel:i%2?'store':'web'}
    :index===1 ? {currency:'USD',amount:Math.round((17+i*1.21)*100)/100,method:'card'}
    :{channel:'email',template:'order-confirmed',locale:'en'}
  return {kind:'message',topic:type,id:'sample-'+String(i+1).padStart(7,'0'),keys:key,
    tag:[i%2?'store':'web','card','email'][index],at,born:at-19-i%100,attempt:1,
    body:JSON.stringify({event:type,orderId:key,...data,createdAt:new Date(at-19-i%100).toISOString()})}
}

export function clock(at?:number){
  if(!at)return '—'
  const t=new Date(at)
  return t.toTimeString().slice(0,8)+'.'+String(t.getMilliseconds()).padStart(3,'0')
}

export function searchable(e:Entry,q:string){
  const s=q.trim().toLowerCase()
  return !s || [e.topic,e.tag,e.keys,e.id,e.detail,e.body].some(x=>x?.toLowerCase().includes(s))
}

export function rawBody(e:Entry){
  if(e.kind==='route'&&!e.body)return JSON.stringify({topic:e.topic,routes:e.routes??null,status:e.detail})
  return e.body??''
}

// Keep the original number tokens and escapes, including integers above 2^53.
// Vue inserts these tokens as text nodes, never as HTML from a message.
export function highlight(raw:string){
  const plain=[{type:'plain',value:raw}]
  if(!raw||raw.length>65536)return plain
  try{JSON.parse(raw)}catch{return plain}
  const tokens=raw.match(/"(?:\\.|[^"\\])*"|true|false|null|-?[\d.]+(?:[eE][+-]?\d+)?|[{}\[\]:,]/g)||[]
  if(tokens.length>9000)return plain
  let indent=0
  const nl=()=>'\n'+'  '.repeat(Math.min(32,indent))
  return tokens.map((v,i)=>{
    let value=v,type='plain'
    const prev=tokens[i-1],next=tokens[i+1]
    if(v==='{'||v==='['){indent++;if(next!=='}'&&next!==']')value+=nl()}
    else if(v==='}'||v===']'){indent--;if(prev!=='{'&&prev!=='[')value=nl()+v}
    else if(v===',')value+=nl()
    else if(v===':')value+=' '
    else type=next===':'?'key':v[0]==='"'?'str':'num'
    return {type,value}
  })
}
