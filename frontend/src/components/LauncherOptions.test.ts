import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, render, screen, fireEvent } from '@testing-library/svelte'
import LauncherOptions from './LauncherOptions.svelte'
import { api } from '../lib/api'
import { applyDisplay, defaults, loadPreferences, clientStarted, preferMods, gamePreference } from '../lib/preferences'
import type { State } from '../lib/types'

vi.mock('../lib/api',()=>({
  api:{
    afterLaunch:vi.fn(),
    importerInfo:vi.fn(async()=>({name:'ZZMI',client:'D:/Client',gameFolder:'D:/Other',root:'D:/ZZMI',mods:'D:/ZZMI/Mods',
      display:{input:false,mute_warnings:true,input_disable_mode:'MODS',log_level:'WARNING',clear_unknown_settings:null,manage_xxmi_dll_config:true},
      version:'1.2',timeout:30,matched:false,suggested:false,pre:false,post:false,elevated:true,issue:'路径不一致',canManage:false})),
  },
  errText:String
}))

const renderSettings=()=>render(LauncherOptions,{id:'zzz',title:'绝区零',state:{version:'0.14.0',net:{proxyOn:false,tunnelUp:true}} as State,diagnostics:true})
it('ignores invalid stored preferences and unsupported games',()=>{
  localStorage.setItem('silverwolf.display-and-launch.v1','{')
  expect(loadPreferences()).toEqual(defaults())
  localStorage.setItem('silverwolf.display-and-launch.v1', JSON.stringify({
    after:'run', scale:0, contrast:'true', games:{unknown:{seconds:15,mods:'on'},zzz:{seconds:-1,mods:'yes'}}
  }))
  expect(loadPreferences()).toEqual({...defaults(),games:{zzz:{seconds:60,mods:'auto'}}})
})
afterEach(()=>{cleanup();localStorage.clear();applyDisplay(defaults());vi.clearAllMocks()})
it('stores a per-game wait and mod choice without changing another importer',async()=>{
  renderSettings()
  await fireEvent.change(screen.getByLabelText('客户端等待时间'),{target:{value:'120'}})
  await fireEvent.change(screen.getByLabelText('默认使用 MOD'),{target:{value:'off'}})
  expect(gamePreference('zzz').seconds).toBe(120)
  expect(preferMods('zzz',true)).toBe(false)
  expect(gamePreference('wuwa').seconds).toBe(60)
  expect(preferMods('genshin',false)).toBe(true)
  await fireEvent.click(screen.getByText('恢复本组默认'))
  expect(gamePreference('zzz').seconds).toBe(60)
  expect(preferMods('zzz',true)).toBe(true)
})
it('changes only Silver Wolf after client detection',async()=>{
  renderSettings()
  await clientStarted()
  expect(api.afterLaunch).not.toHaveBeenCalled()
  await fireEvent.change(screen.getByLabelText('游戏启动后'),{target:{value:'minimise'}})
  expect(api.afterLaunch).not.toHaveBeenCalled()
  await clientStarted()
  expect(api.afterLaunch).toHaveBeenCalledWith('minimise')
  await fireEvent.click(screen.getByText('启动器'))
  await fireEvent.change(screen.getByLabelText('界面缩放'),{target:{value:'110'}})
  expect(loadPreferences().scale).toBe(110)
  expect(document.documentElement.style.getPropertyValue('--ui-scale')).toBe('1.1')
  await fireEvent.change(screen.getByLabelText('界面主题'),{target:{value:'high'}})
  expect(document.documentElement.dataset.contrast).toBe('high')
})
it('shows both separate paths and a read-only proxy status',async()=>{
  renderSettings()
  await fireEvent.click(screen.getByRole('button',{name:'ZZMI'}))
  expect(await screen.findByText('路径不一致')).toBeTruthy()
  expect(screen.getByText('D:/Client')).toBeTruthy()
  expect(screen.getByText('D:/Other')).toBeTruthy()
  expect((screen.getByRole('button',{name:'打开 MOD 目录'}) as HTMLButtonElement).disabled).toBe(true)
  await fireEvent.click(screen.getByText('输入与日志'))
  expect(screen.getByText('仅 MOD')).toBeTruthy()
  expect(screen.getByText('警告')).toBeTruthy()
  expect(screen.getByText('未设置')).toBeTruthy()
  await fireEvent.click(screen.getByText('高级 · 诊断'))
  expect(screen.getByText('系统代理')).toBeTruthy()
  expect(screen.getByText('未开启')).toBeTruthy()
  expect(screen.getByText('隧道网卡')).toBeTruthy()
  expect(screen.getByText('已检测到')).toBeTruthy()
  expect(screen.queryByRole('switch')).toBeNull()
})
it('ignores an old component response after the selected game changes', async () => {
  const info = await api.importerInfo('zzz')
  let resolve!: (value: typeof info) => void
  const delayed = new Promise<typeof info>(done => { resolve = done })
  vi.mocked(api.importerInfo).mockReturnValueOnce(delayed)
    .mockResolvedValueOnce({...info, name:'WWMI', root:'D:/WWMI', issue:'请检查 WWMI 路径'})
  const { rerender } = renderSettings()
  await fireEvent.click(screen.getByRole('button', {name:'ZZMI'}))
  await rerender({id:'wuwa', title:'鸣潮'})
  expect(await screen.findByText('D:/WWMI')).toBeTruthy()
  resolve(info)
  await delayed
  expect(screen.getByText('请检查 WWMI 路径')).toBeTruthy()
  expect(screen.queryByText('D:/ZZMI')).toBeNull()
})
