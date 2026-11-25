import {describe, expect, it} from 'vitest'
import {PostedFilter} from '@/api/gen/batch'
import {EMPTY_BATCH_FILTER, toBatchRequest} from './filter'

describe('toBatchRequest', () => {
  it('passes the posted filter to the request', () => {
    expect(toBatchRequest(EMPTY_BATCH_FILTER, 'DD.MM.YYYY', '0')?.posted).toBe(PostedFilter.POSTED_FILTER_UNSPECIFIED)
    const req = toBatchRequest({...EMPTY_BATCH_FILTER, posted: PostedFilter.POSTED_FILTER_YES}, 'DD.MM.YYYY', '5')
    expect(req?.posted).toBe(PostedFilter.POSTED_FILTER_YES)
    expect(req?.account_id).toBe('5')
  })

  it('passes the operation types and the number', () => {
    const none = toBatchRequest(EMPTY_BATCH_FILTER, 'DD.MM.YYYY', '0')
    expect(none).toMatchObject({operation_ids: [], number: ''})
    const req = toBatchRequest({...EMPTY_BATCH_FILTER, operationIds: ['purch', 'sales'], number: '12'}, 'DD.MM.YYYY', '0')
    expect(req).toMatchObject({operation_ids: ['purch', 'sales'], number: '12'})
  })

  it('passes the counterparty id and defaults to any', () => {
    expect(toBatchRequest(EMPTY_BATCH_FILTER, 'DD.MM.YYYY', '0')?.counterparty_id).toBe('0')
    expect(toBatchRequest(EMPTY_BATCH_FILTER, 'DD.MM.YYYY', '0', '7')?.counterparty_id).toBe('7')
  })
})
