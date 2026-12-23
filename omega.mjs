// Omega's Node SDK dispatches the Go executable and persists each workflow boundary.
import { AgentWorkflowRunner, OmegaRuntime, ProviderRegistry, ToolRegistry,
  inputStep, toolStep, agentStep, outputStep, defineWorkflow, tool } from '@future-agi/omega-core'
import { execFile } from 'node:child_process'
import { promisify } from 'node:util'
import { readFileSync, writeFileSync, existsSync, renameSync, appendFileSync } from 'node:fs'
import { join } from 'node:path'
const [exe, dir] = process.argv.slice(2)
const checkpoint = join(dir,'omega.json')
const log = (event, details={}) => appendFileSync(join(dir,'events.jsonl'), JSON.stringify({time:new Date().toISOString(),event,...details})+'\n')
const call = async stage => {
  log('started',{stage})
  const {stdout} = await promisify(execFile)(exe,['-stage',stage,'-dir',dir],{maxBuffer:1048576})
  return JSON.parse(stdout)
}
const tools = new ToolRegistry()
for (const stage of ['inspect','verify']) tools.register(tool({name:stage,description:'Execute the Go '+stage+' check',inputSchema:{}, execute:()=>call(stage)}))
const providers=new ProviderRegistry()
const agents=['repair','handover'].map(id=>{
  providers.register({id,supports:['text'],generate: async()=>({content:JSON.stringify(await call(id))})})
  return {id,name:id,instructions:'Use the saved evidence for this run.',model:id,tools:[]}
})
const workflow=defineWorkflow({id:'readme-check',name:'NightProof',steps:[
  inputStep(),toolStep('inspect','inspect',{arguments:{}}),
  agentStep('repair',agents[0],{input:'Propose a minimal documentation fix using the inspection results.'}),
  toolStep('verify','verify',{arguments:{}}),
  agentStep('handover',agents[1],{input:'Summarize only verified outcomes and outstanding issues.'}),
  outputStep('final',{inputFrom:'nodes.handover.content'})
]}).workflow
const runner=new AgentWorkflowRunner({runtime:new OmegaRuntime({tools,providers}),agents,onEvent:event=>{
  if(event.kind!=='workflow.checkpointed')return
  writeFileSync(checkpoint+'.tmp',JSON.stringify(event.checkpoint))
  renameSync(checkpoint+'.tmp',checkpoint)
  log('checkpoint',{step:event.checkpoint.superstep,next:event.checkpoint.nextNodeIds})
  if(process.env.NIGHTPROOF_INTERRUPT==='1' && event.checkpoint.nextNodeIds.includes('repair')){
    writeFileSync(join(dir,'interrupted'),'SIGKILL')
    log('controlled kill',{signal:'SIGKILL',pid:process.pid})
    process.kill(process.pid,'SIGKILL')
  }
}})
let result
if(existsSync(checkpoint)){
 const saved=JSON.parse(readFileSync(checkpoint))
 log('resumed',{step:saved.superstep})
 result=await runner.resume(workflow,{input:saved.state.input},{checkpoint:saved})
}else result=await runner.run(workflow,{input:{name:'README'}})
if(!existsSync(join(dir,'handover.json')))throw Error('Workflow did not finish: '+JSON.stringify(result).slice(-1400))
log('finished')
