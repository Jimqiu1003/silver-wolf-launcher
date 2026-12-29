import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from './api'
import { coverField, galleryFor, getChoice, originalID, remember } from './posters'
vi.mock('./api',()=>({api:{artwork:vi.fn(),posters:vi.fn()},errText:String}))
const image = (custom:boolean) => ({state:'ok',value:{uri:'data:image/jpeg;base64,AA',isDefault:!custom}})
function mock(custom = false) {
  vi.mocked(api.artwork).mockResolvedValue({gameId:'zzz',hero:image(custom),card:image(false)} as never)
  vi.mocked(api.posters).mockResolvedValue([
    {id:'a',name:'海',url:'/local-posters/zzz/a',focus:35},
    {id:'b',name:'山',url:'/local-posters/zzz/b',focus:61},
    {id:'foreign',name:'x',url:'/local-posters/hsr/foreign'},
    {id:'url',name:'y',url:'https://example.invalid/image'},
  ])
}
afterEach(()=>{localStorage.clear();vi.resetAllMocks()})
describe('本机海报',()=>{
  it('原有自定义图优先，保留内置封面入口，不读取其它游戏或外部 URL',async()=>{
    mock(true)
    const g = await galleryFor('zzz')
    expect(g.posters.map(p=>p.id)).toEqual(['a','b'])
    expect(getChoice(g,'hero').id).toBe(originalID)
    expect(coverField(g,'hero').value.URI).toContain('data:image/')
  })
  it('首次只跟随海报，横竖取景与不同游戏单独保存',async()=>{
    mock()
    const g = await galleryFor('zzz')
    remember('zzz','hero',{id:'b',focus:82})
    expect(getChoice(g,'card')).toEqual({id:'b',focus:61})
    remember('zzz','card',{id:'a',focus:10})
    remember('hsr','hero',{id:'a',focus:42})
    expect(getChoice(g,'hero')).toEqual({id:'b',focus:82})
    expect(getChoice(g,'card')).toEqual({id:'a',focus:10})
    expect(coverField(g,'card').value.URI).toBe('/local-posters/zzz/a')
    expect(coverField(g,'hero').value.URI).toBe('/local-posters/zzz/b')
    remember('zzz','hero',{id:'b',focus:180})
    expect(getChoice(g,'hero').focus).toBe(42)
    g.posters.pop()
    expect(getChoice(g,'hero').id).toBe('a')
  })
  it('读取失败或本地存储失效时恢复原图，不改文件',async()=>{
    mock(true)
    vi.mocked(api.posters).mockRejectedValue(new Error('offline'))
    const g = await galleryFor('zzz')
    expect(g.warning).toContain('无法读取')
    expect(coverField(g,'hero')).toEqual(g.original.Hero)
    const spy = vi.spyOn(Storage.prototype,'setItem').mockImplementation(()=>{throw new Error('unavailable')})
    try {expect(remember('zzz','card',{id:'b',focus:10})).toBe(false)} finally {spy.mockRestore()}
  })
})
