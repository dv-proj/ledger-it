import {ref} from 'vue'

// Запрос на создание договора от команды реестра (меню, панель): вкладка договоров, открывшись или уже будучи открытой, забирает его и открывает редактор
export interface ContractNewRequest {
  seq: number
}

export const contractNewRequest = ref<ContractNewRequest | null>(null)
let seq = 0

export function postContractNewRequest(): void {
  contractNewRequest.value = {seq: ++seq}
}
