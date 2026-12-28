import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, expect, it, vi } from 'vitest'
import Lab from './Lab.svelte'
import { defaults, savePreferences } from '../lib/preferences'
import { api } from '../lib/api'
import type { LabStatus } from '../lib/api'

vi.mock('../lib/api', () => ({
  api: {
    artwork: vi.fn(),
    labStatus: vi.fn(async () => ({ version:'4.0.0', server:'zizzy', phase:'idle', clientIssue:'缺少入口', ports:null })),
    labAction: vi.fn(async () => '操作完成'),
    labLaunch: vi.fn(async () => '已检测到客户端'),
    afterLaunch: vi.fn(async () => {}),
    labPlayers: vi.fn(async () => [])
  },
  errText: String
}))
afterEach(() => { cleanup(); vi.clearAllMocks(); localStorage.clear() })
it('keeps server controls available without a private client and reads saves on demand',async () => {
  render(Lab,{gameId:'wuwa',title:'鸣潮'})
  await screen.findByText('缺少入口')
  expect((screen.getByText('启动游戏') as HTMLButtonElement).disabled).toBe(true)
  expect(api.labPlayers).not.toHaveBeenCalled()
  await fireEvent.click(screen.getByText('启动服务端'))
  await waitFor(() => expect(api.labAction).toHaveBeenCalledWith('wuwa','start'))
  await fireEvent.click(screen.getByText('读取账号与背包'))
  await screen.findByText('此服务端暂无本地账号')
})

it('displays the verified service independently of the client and clears sidebar on exit', async () => {
  const onStatus = vi.fn(), onMods = vi.fn()
  vi.mocked(api.labStatus).mockResolvedValueOnce({
    version: '4.0.0', server: 'zizzy', phase: 'ready', clientIssue: '缺少入口',
    modIssue: 'WWMI 已安装，尚未指定游戏目录', importer: 'WWMI',
    ports: [{role:'配置', protocol:'TCP', port:5500, pid:7, verified:true, conflict:false}],
  } as LabStatus)
  const view = render(Lab, {gameId:'wuwa', title:'鸣潮', onStatus, onMods})
  await screen.findByText('PID 7')
  expect(onStatus).toHaveBeenCalledWith({game:false,server:true})
  expect(screen.getByText('更换封面')).toBeTruthy()
  expect((screen.getByText('停止服务端') as HTMLButtonElement).disabled).toBe(false)
  await fireEvent.click(screen.getByRole('checkbox'))
  expect((screen.getByText('启动游戏') as HTMLButtonElement).disabled).toBe(true)
  await fireEvent.click(screen.getByText('管理 MOD'))
  expect(onMods).toHaveBeenCalledOnce()
  view.unmount()
  expect(onStatus).toHaveBeenLastCalledWith(null)
})

function localState(overrides:Partial<LabStatus> = {}):LabStatus {
  return {
    server:'Cecilia', line:'3.5.1', serverVersion:'CNBetaWin3.5.1', version:'3.5.1', client:'local', dir:'beta',
    importer:'ZZMI', channel:'local', canUpdate:false, canImport:false, phase:'idle', message:'',
    serverIssue:'', clientIssue:'', modIssue:'', launchIssue:'', ports:null, gamePID:0, localConnection:false,
    editions:[
      {id:'live',label:'正式版 3.4',version:'',client:'live',installing:true},
      {id:'local',label:'原有测试版 3.5.1',version:'3.5.1',client:'local',installing:false}
    ],
    ...overrides
  }
}

it('launches the matching local preset by default and pins the command to the shown channel',async()=>{
  vi.mocked(api.labStatus).mockResolvedValue(localState())
  render(Lab,{gameId:'zzz',title:'绝区零'})
  const btn = await screen.findByText('启动游戏') as HTMLButtonElement
  expect(btn.disabled).toBe(false)
  expect((screen.getByRole('checkbox') as HTMLInputElement).checked).toBe(true)
  expect(screen.queryByText('检查更新')).toBeNull()
  await fireEvent.click(btn)
  await waitFor(()=>expect(api.labAction).toHaveBeenCalledWith('zzz','mods','local'))
})

it('clears private records and disables client launch after selecting an incomplete release',async()=>{
  const installed = localState()
  const partial = localState({channel:'live',canUpdate:true,dir:'prod',version:'',serverVersion:'CNPRODWin3.4.0',
    clientIssue:'客户端不完整',modIssue:'其他目录'})
  vi.mocked(api.labStatus).mockResolvedValueOnce(installed).mockResolvedValueOnce(installed).mockResolvedValue(partial)
  vi.mocked(api.labPlayers).mockResolvedValueOnce([{uid:'42',name:'本地角色甲',level:'',items:[]}])
  render(Lab,{gameId:'zzz',title:'绝区零'})
  await fireEvent.click(await screen.findByText('读取角色与装备'))
  await screen.findByText('本地角色甲')
  await waitFor(()=>expect((screen.getByRole('button',{name:/正式版 3.4/}) as HTMLButtonElement).disabled).toBe(false))
  await fireEvent.click(screen.getByRole('button',{name:/正式版 3.4/}))
  await screen.findByText('客户端不完整')
  expect(api.labAction).toHaveBeenCalledWith('zzz','select-live','local')
  expect(screen.queryByText('本地角色甲')).toBeNull()
  expect((screen.getByText('启动游戏') as HTMLButtonElement).disabled).toBe(true)
  expect((screen.getByText('启动服务端') as HTMLButtonElement).disabled).toBe(false)
  expect(screen.getByText('检查更新')).toBeTruthy()
})

it('limits rendered inventory rows and searches all entries across pages',async()=>{
  vi.mocked(api.labStatus).mockResolvedValue(localState({phase:'ready',server:'AstaPS',importer:'GIMI',launchIssue:'使用预设'}))
  const items = Array.from({length:10446},(_,i)=>({id:String(i),name:'背包条目'+i,count:'3'}))
  vi.mocked(api.labPlayers).mockResolvedValueOnce([{uid:'77',name:'本地角色乙',level:'50',items}])
  render(Lab,{gameId:'genshin',title:'原神'})
  await fireEvent.click(await screen.findByText('读取账号与背包'))
  await fireEvent.click(await screen.findByText('本地角色乙'))
  const field = await screen.findByRole('searchbox')
  expect(screen.getAllByRole('listitem')).toHaveLength(40)
  await fireEvent.click(screen.getByText('下一页'))
  expect(screen.getByText('背包条目40')).toBeTruthy()
  await fireEvent.input(field,{target:{value:'10445'}})
  expect(screen.getAllByRole('listitem')).toHaveLength(1)
  expect(screen.getByText('背包条目10445')).toBeTruthy()
  expect((screen.getByRole('button',{name:/正式版 3.4/}) as HTMLButtonElement).disabled).toBe(true)
})

it('uses the selected edition and game preference, and waits for successful launch before minimising',async()=>{
  savePreferences({...defaults(),after:'minimise',games:{zzz:{seconds:90,mods:'off'},wuwa:{seconds:30,mods:'on'}}})
  vi.mocked(api.labStatus).mockResolvedValue(localState())
  vi.mocked(api.labLaunch).mockRejectedValueOnce(new Error('等待超时'))
  render(Lab,{gameId:'zzz',title:'绝区零'})
  const button = await screen.findByText('启动游戏')
  expect((screen.getByRole('checkbox') as HTMLInputElement).checked).toBe(false)
  await fireEvent.click(button)
  await screen.findByText(/等待超时/)
  expect(api.labLaunch).toHaveBeenCalledWith('zzz','local',false,90)
  expect(api.afterLaunch).not.toHaveBeenCalled()
  await waitFor(()=>expect((button as HTMLButtonElement).disabled).toBe(false))
  await fireEvent.click(button)
  await waitFor(()=>expect(api.afterLaunch).toHaveBeenCalledWith('minimise'))
  expect(api.afterLaunch).toHaveBeenCalledTimes(1)
})

it('lets the user cancel a cold start without enabling a channel switch or a second launch',async()=>{
  vi.mocked(api.labStatus).mockResolvedValue(localState({phase:'starting',server:'AstaPS',importer:'GIMI'}))
  render(Lab,{gameId:'genshin',title:'原神'})
  await fireEvent.click(await screen.findByText('取消启动'))
  expect(api.labAction).toHaveBeenCalledWith('genshin','stop','local')
  expect((screen.getByText('启动游戏') as HTMLButtonElement).disabled).toBe(true)
  expect((screen.getByText('读取账号与背包') as HTMLButtonElement).disabled).toBe(true)
})

it('requires GIMI when no standalone private launcher exists, even if the preset needs attention',async()=>{
  vi.mocked(api.labStatus).mockResolvedValue(localState({server:'AstaPS',importer:'GIMI',launchIssue:'使用预设',modIssue:'未选择私服目录'}))
  render(Lab,{gameId:'genshin',title:'原神'})
  await screen.findByText('通过 GIMI 启动')
  expect(screen.queryByRole('checkbox')).toBeNull()
  expect((screen.getByText('启动游戏') as HTMLButtonElement).disabled).toBe(true)
  expect((screen.getByText('启动服务端') as HTMLButtonElement).disabled).toBe(false)
})
