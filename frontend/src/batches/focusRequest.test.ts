import {beforeEach, describe, expect, it} from 'vitest'
import {useTabs} from '@/tabs/store'
import {batchFocusRequest, postBatchFocusRequest, takeBatchFocusRequest} from './focusRequest'
import {openBatch} from './openTab'

describe('batch focus request', () => {
  beforeEach(() => {
    batchFocusRequest.value = null
    useTabs().clear()
  })

  it('is taken once and then cleared', () => {
    expect(takeBatchFocusRequest()).toBeUndefined()
    postBatchFocusRequest('7')
    expect(batchFocusRequest.value?.id).toBe('7')
    expect(takeBatchFocusRequest()).toBe('7')
    expect(takeBatchFocusRequest()).toBeUndefined()
  })

  it('gives every post a new seq so a repeated request is noticed', () => {
    postBatchFocusRequest('7')
    const first = batchFocusRequest.value
    postBatchFocusRequest('7')
    expect(batchFocusRequest.value).not.toBe(first)
    expect(batchFocusRequest.value!.seq).toBeGreaterThan(first!.seq)
  })

  it('openBatch activates the GL entries tab and leaves the request for it', () => {
    openBatch('9')
    expect(useTabs().activeId.value).toBe('batches')
    expect(batchFocusRequest.value?.id).toBe('9')
  })
})
