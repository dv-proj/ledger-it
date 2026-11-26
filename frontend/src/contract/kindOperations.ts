import type {ContractOperation} from '@/api/gen/contract'
import {useEnums} from '@/enums/store'

// Операции, разрешенные виду договора: тонкая обертка над кэшем перечислений (useEnums)
export function useKindOperations() {
  const enums = useEnums()

  /** Догружает кэш перечислений, только если он еще не загружен. */
  async function load(kindId: string): Promise<void> {
    if (!kindId || enums.loaded.value) return
    await enums.load()
  }

  const of = (kindId: string | undefined): ContractOperation[] => enums.contractKindOperations(kindId)

  return {load, of}
}
