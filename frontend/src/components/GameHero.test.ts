import { afterEach,expect,it,vi } from 'vitest'
import { cleanup,fireEvent,render,screen,waitFor } from '@testing-library/svelte'
import GameHero from './GameHero.svelte'
import { api } from '../lib/api'
vi.mock('../lib/api',()=>({api:{artwork:vi.fn(),posters:vi.fn(),setArtwork:vi.fn(),resetArtwork:vi.fn()},errText:String}))
const props={gameId:'wuwa',gameName:'鸣潮',detail:'本机',versionLabel:'4.0'}
const img={state:'ok',value:{uri:'data:image/png;base64,AA',isDefault:true}}
const poster=(id:string,key:string)=>({name:'封面'+key,id:key,url:'/local-posters/'+id+'/'+key,focus:25})
afterEach(()=>{cleanup();localStorage.clear();vi.resetAllMocks()})
it('切图跨重挂载保存，切换游戏库图不删除原始自定义封面',async()=>{
  vi.mocked(api.artwork).mockResolvedValue({gameId:'wuwa',hero:img,card:img} as never)
  vi.mocked(api.posters).mockResolvedValue([poster('wuwa','1'),poster('wuwa','2')])
  let page=render(GameHero,props)
  await fireEvent.click(await screen.findByRole('button',{name:'上一张海报'}))
  expect(page.container.querySelector('.hero-art img')?.getAttribute('src')).toMatch(/wuwa\/2$/)
  await fireEvent.click(screen.getByText('更换封面'))
  await fireEvent.click(screen.getByText('游戏库卡片'))
  await fireEvent.click(screen.getByText('封面1'))
  await fireEvent.input(screen.getByLabelText('画面位置'),{target:{value:'57'}})
  expect(page.container.querySelector('.hero-art img')?.getAttribute('src')).toMatch(/wuwa\/2$/)
  page.unmount()
  page=render(GameHero,props)
  await screen.findByRole('button',{name:'下一张海报'})
  expect(page.container.querySelector('.hero-art img')?.getAttribute('src')).toMatch(/wuwa\/2$/)
  expect(api.resetArtwork).not.toHaveBeenCalled()
  expect(api.setArtwork).not.toHaveBeenCalled()
})
it('慢响应不能覆盖刚切换的游戏',async()=>{
  let finish!:(v:any)=>void
  vi.mocked(api.artwork).mockImplementation(async id=>({gameId:id,hero:img,card:img}) as never)
  vi.mocked(api.posters).mockImplementationOnce(()=>new Promise(resolve=>finish=resolve)).mockResolvedValueOnce([poster('zzz','2')])
  const page=render(GameHero,props)
  await page.rerender({...props,gameId:'zzz',gameName:'绝区零'})
  await waitFor(()=>expect(page.container.querySelector('.hero-art img')?.getAttribute('src')).toMatch(/zzz\/2$/))
  finish([poster('wuwa','1')])
  await Promise.resolve()
  expect(page.container.querySelector('.hero-art img')?.getAttribute('src')).toMatch(/zzz\/2$/)
})
