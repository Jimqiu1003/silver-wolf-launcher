import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import Mods from '../pages/Mods.svelte'
import { api } from '../lib/api'
import type { ModsView } from '../lib/view'

vi.mock('../lib/api',()=>({
  api: { labMods:vi.fn(), editMods:vi.fn(), inspectMod:vi.fn(), browse:vi.fn(), openModFolder:vi.fn() },
  errText: (e: Error)=>e.message
}))

const group = 'Playable Characters\\Some Agent - Ice'
const example = (name:string, enabled:boolean, tag:string) => ({
  name, dirName:name, relPath:group+'\\'+(enabled?'':'DISABLED ')+name, enabled, canToggle:true,
  detail:{group, tags:[tag],author:'Archer',notes:'',favorite:false,modified:1,preview:false},
})
const mods = [example('Lake',true,'Outfit'),example('Forest',false,'Recolor')]
const fixture: ModsView = {state:'ok', value:{items:mods, conflicts:[], library:{
  revision:'r1',groups:[{name:'Some Agent - Ice',path:group}],undo:true,skipped:0,
  presets:[{name:'Test',enabled:1,total:2,compatible:true}],
}}}
beforeEach(()=>{
  vi.resetAllMocks()
  vi.mocked(api.labMods).mockResolvedValue(fixture)
  vi.mocked(api.editMods).mockResolvedValue('已保存')
  vi.mocked(api.inspectMod).mockResolvedValue({preview:'',bindings:['Alt T'],files:3,ini:1,bytes:8192,partial:false})
})
afterEach(cleanup)
async function page() {
  render(Mods,{gameId:'zzz'})
  await screen.findByText('Lake')
}
const button = (name:string)=>screen.getByRole('button',{name})
it('searches character metadata, translated tags and notes without changing files',async()=>{
  await page()
  const search=screen.getByLabelText('搜索 MOD')
  await fireEvent.input(search,{target:{value:'agent 配色 archer'}})
  expect(screen.getByText('Forest')).toBeTruthy()
  expect(screen.queryByText('Lake')).toBeNull()
  await fireEvent.click(screen.getByLabelText('全选当前结果'))
  await fireEvent.click(button('启用所选'))
  expect(api.editMods).toHaveBeenCalledWith('zzz','r1',{action:'enable',paths:[mods[1].relPath]})
  await waitFor(()=>expect(api.labMods).toHaveBeenCalledTimes(2))
})
it('requires confirmation before a batch and does not replay stale requests',async()=>{
  await page()
  await fireEvent.click(screen.getByLabelText('全选当前结果'))
  await fireEvent.click(button('停用所选'))
  expect(api.editMods).not.toHaveBeenCalled()
  await fireEvent.click(button('取消'))
  expect(api.editMods).not.toHaveBeenCalled()
  await fireEvent.click(button('停用所选'))
  await fireEvent.click(button('确认'))
  expect(api.editMods).toHaveBeenCalledWith('zzz','r1',{action:'disable',paths:mods.map(m=>m.relPath)})
})
it('reads details on demand and preserves a failed switch',async()=>{
  await page()
  expect(api.inspectMod).not.toHaveBeenCalled()
  await fireEvent.click(screen.getByText('Forest'))
  expect(await screen.findByText('Alt T')).toBeTruthy()
  expect(api.inspectMod).toHaveBeenCalledWith('zzz','r1',mods[1].relPath)
  vi.mocked(api.editMods).mockRejectedValueOnce(new Error('列表已变化'))
  const target=screen.getByRole('switch',{name:'切换 Forest'})
  await fireEvent.click(target)
  expect(await screen.findByText('列表已变化')).toBeTruthy()
  expect(target.getAttribute('aria-checked')).toBe('false')
})
it('restores only the requested named configuration',async()=>{
  await page()
  await fireEvent.click(button('方案 · 1'))
  await fireEvent.click(button('应用'))
  expect(api.editMods).not.toHaveBeenCalled()
  await fireEvent.click(button('确认'))
  expect(api.editMods).toHaveBeenCalledWith('zzz','r1',{action:'restore',name:'Test'})
})
it('imports only after the user picks a source and target',async()=>{
  vi.mocked(api.browse).mockResolvedValueOnce('C:\\temp\\sample.zip')
  await page()
  await fireEvent.click(button('导入 MOD'))
  await fireEvent.click(button('选择 ZIP'))
  await screen.findByText('C:\\temp\\sample.zip')
  expect((button('复制并导入') as HTMLButtonElement).disabled).toBe(true)
  await fireEvent.change(screen.getByLabelText('目标分组'),{target:{value:group}})
  await fireEvent.click(button('复制并导入'))
  expect(api.editMods).toHaveBeenCalledWith('zzz','r1',{action:'import',group,source:'C:\\temp\\sample.zip'})
})
