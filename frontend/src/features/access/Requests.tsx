import {useState} from 'react';
import type {Api,Dataset,Member} from '../../shared/api';
import {Page,read} from '../../shared/ManagementPage';
import {useData,Panel,Feedback,errorText} from '../../shared/ui';

type Request={id:string;datasetId:string;accountId:string;stores:string[];reason:string;status:string};
export function Requests({api,admin}:{api:Api;admin:boolean}){
 const list=useData<{requests:Request[];datasets:Dataset[]}>(api,'/access');
 const members=useData<Member[]>(api,admin?'/admin/members':null);
 const [error,setError]=useState('');
 async function send(path:string,body:object){
   setError('');
   try{await api('/access'+path,{method:'POST',body});await list.refresh()}
   catch(e){setError(errorText(e))}
 }
 return <Page title="数据访问申请" description="审批通过后，指定的门店范围会替换该数据集的原授权。">
 <Feedback error={error||list.error}/>
 {!admin&&<form className="form-grid" onSubmit={event=>{
 event.preventDefault();
 const data=new FormData(event.currentTarget);
 void send('',{datasetId:read(data,'dataset'),reason:read(data,'reason'),stores:read(data,'stores').split('、').map(s=>s.trim()).filter(Boolean)})
 }}>
 <label>数据集<select required name="dataset">{list.data?.datasets.map(d=><option key={d.id} value={d.id}>{d.name}</option>)}</select></label>
 <label>门店<input name="stores" placeholder="顿号分隔，留空代表全部门店"/></label>
 <label>申请原因<input name="reason" required/></label><button className="primary">提交申请</button></form>}
 <Panel title="申请记录">{list.data?.requests.map(r=><div className="item" key={r.id}>
 <div><strong>{members.data?.find(m=>m.id===r.accountId)?.display_name} · {list.data?.datasets.find(d=>d.id===r.datasetId)?.name}</strong>
 <p>{r.stores.join('、')||'全部门店'} · {r.reason}</p></div>
 <span>{({pending:'待审批',approved:'已批准',returned:'已退回'} as Record<string,string>)[r.status]}</span>
 {admin&&r.status==='pending'&&<><button onClick={()=>void send('/'+r.id,{approve:true})}>批准</button><button onClick={()=>void send('/'+r.id,{approve:false})}>退回</button></>}
 </div>)}</Panel></Page>
}
