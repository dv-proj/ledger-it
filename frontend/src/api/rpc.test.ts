import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {RpcError, databaseService, referenceService} from './rpc'

const fetchMock = vi.fn<typeof fetch>()

const jsonResponse = (body: unknown, init?: ResponseInit): Response =>
  new Response(JSON.stringify(body), {status: 200, ...init})

beforeEach(() => {
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  fetchMock.mockReset()
  vi.unstubAllGlobals()
})

describe('rpc client', () => {
  it('sends a JSON-RPC request and decodes the result', async () => {
    fetchMock.mockResolvedValue(jsonResponse({jsonrpc: '2.0', id: 1, result: {path: '/a.ledgerit', title: 'T'}}))

    const info = await databaseService.createDatabase({
      path: '/a.ledgerit',
      title: 'T',
      language: 'en_US',
      currency: {id: 'USD', symbol: '$', name: 'Dollar', denom: 100},
      separator: ':',
      test_data: true,
    })

    expect(info).toEqual({path: '/a.ledgerit', title: 'T'})
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe('/rpc')
    expect(init?.method).toBe('POST')
    const body = JSON.parse(String(init?.body))
    expect(body.jsonrpc).toBe('2.0')
    expect(body.method).toBe('ledger.DatabaseService.CreateDatabase')
    // ts-proto toJSON отдаёт json-имена полей (testData); protojson на сервере принимает оба варианта
    expect(body.params).toMatchObject({path: '/a.ledgerit', testData: true, currency: {id: 'USD', denom: 100}})
  })

  it('decodes repeated fields', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({jsonrpc: '2.0', id: 1, result: {currencies: [{id: 'EUR', symbol: '', name: 'Euro', denom: 100}]}}),
    )
    const res = await referenceService.listCurrencies({language: 'en_US'})
    expect(res.currencies).toHaveLength(1)
    expect(res.currencies[0].id).toBe('EUR')
    expect(JSON.parse(String(fetchMock.mock.calls[0][1]?.body)).method).toBe('ledger.ReferenceService.ListCurrencies')
  })

  it('throws RpcError for a JSON-RPC error', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({jsonrpc: '2.0', id: 1, error: {code: -32000, message: 'boom', data: {x: 1}}}),
    )
    const err = await referenceService.listCurrencies({language: 'x'}).catch((e: unknown) => e)
    expect(err).toBeInstanceOf(RpcError)
    expect(err).toMatchObject({code: -32000, message: 'boom', data: {x: 1}})
  })

  it('throws Error for an HTTP failure', async () => {
    fetchMock.mockResolvedValue(new Response('nope', {status: 500, statusText: 'Server Error'}))
    await expect(referenceService.listCurrencies({language: 'x'})).rejects.toThrow('RPC HTTP error: 500')
  })

  it('throws Error for a transport failure', async () => {
    fetchMock.mockRejectedValue(new TypeError('offline'))
    await expect(referenceService.listCurrencies({language: 'x'})).rejects.toThrow('RPC transport failure: offline')
  })
})
