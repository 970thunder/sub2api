import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import Panel from '../UserAnalyticsPanel.vue'

const calls = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin/userAnalytics', () => ({ getAnalytics: calls }))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))
vi.mock('vue-chartjs', () => ({ Line: { template: '<div />' } }))
vi.mock('vue-i18n', () => ({useI18n: () => ({ locale: {value:'zh'}, t:(k:string)=>k.split('.').pop() })}))

const row = {id: 3,name:'User A',balance:4,amount:2,tokens:22,share:1,requests:1}
function answer(key:string) {
  const values:Record<string,unknown> = {
    overview:{ assets:{ balance:4,users:1,debtors:0 },spend:{annual:2,monthly:1,active:1},spark:[] },
    ranking:{rows:[row],total:42,amount:2},
    trends:{points:[],compare:false},
    insights:{bands:[0,0,1,0,0,0],debt:0,alerts:[],concentration:{total:0}}
  }
  return {since:'2026-09-22',partial:true,as_of:'2026-10-10',result:values[key]}
}
const nativeClose = HTMLDialogElement.prototype.close
beforeEach(()=>{
  // jsdom does not implement native dialog methods.
  HTMLDialogElement.prototype.close = vi.fn()
  calls.mockReset().mockImplementation(answer)
})
afterEach(()=>{ HTMLDialogElement.prototype.close = nativeClose })
describe('User analytics',()=>{
  it('uses wallet-only, non-admin defaults and independently requests token ranks',async()=>{
    const w=mount(Panel)
    await flushPromises()
    expect(calls).toHaveBeenCalledWith('ranking',expect.objectContaining({include_admin:false,combined:false,metric:'amount',page:1,size:10}),expect.anything())
    expect(w.text()).toContain('User A')
    expect(w.text()).toContain('partial')
    await w.get('button[aria-label="next"]').trigger('click')
    await flushPromises()
    expect(calls.mock.calls.at(-1)?.[1].page).toBe(2)
    await w.findAll('.switches button')[1].trigger('click')
    await flushPromises()
    expect(calls.mock.calls.at(-1)?.[1]).toMatchObject({metric:'tokens',page:1})
    await w.findAll('input[type="checkbox"]')[0].setValue(true)
    await flushPromises()
    expect(calls.mock.calls.slice(-4).every(call=>call[1].include_admin)).toBe(true)
    w.unmount()
  })
  it('isolates load failure and retries without losing the other sections',async()=>{
    calls.mockImplementationOnce(()=>Promise.reject(new Error('offline')))
    const w=mount(Panel)
    await flushPromises()
    expect(w.text()).toContain('retry')
    expect(w.text()).toContain('User A')
    await w.get('.state').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('annual')
    expect(w.text()).not.toContain('retry')
    w.unmount()
  })
  it('discards late rank responses after switching filters',async()=>{
    let finish!:(v:unknown)=>void
    calls.mockImplementationOnce(answer).mockImplementationOnce(()=>new Promise(resolve=>{finish=resolve}))
    const w=mount(Panel)
    await flushPromises()
    await w.findAll('.switches button')[2].trigger('click')
    await flushPromises()
    finish({...answer('ranking'),result:{rows:[],total:0,amount:0}})
    await flushPromises()
    expect(w.text()).toContain('User A')
    expect(calls.mock.calls[1][2].aborted).toBe(true)
    w.unmount()
  })
})
