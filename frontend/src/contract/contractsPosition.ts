import {reactive} from 'vue'

/**
 * Позиция на вкладке «Договоры»: выбранные договор и операция (operationContractId - договор этой операции). Живет до
 * закрытия приложения, чтобы заново созданная вкладка вернулась к тем же записям; открытие другой БД сбрасывает
 * позицию вместе с фильтром (resetContractFilter).
 */
export const contractsPosition = reactive({contractId: '', operationId: '', operationContractId: ''})

export function resetContractsPosition(): void {
  Object.assign(contractsPosition, {contractId: '', operationId: '', operationContractId: ''})
}
