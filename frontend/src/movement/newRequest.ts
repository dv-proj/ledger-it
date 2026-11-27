import {ref} from 'vue'

// Запрос на создание документа от команды реестра (меню, панель): вкладка, открывшись или уже будучи открытой, забирает его и открывает редактор
export interface MovementNewRequest {
  seq: number
}

export const movementNewRequest = ref<MovementNewRequest | null>(null)
let seq = 0

export function postMovementNewRequest(): void {
  movementNewRequest.value = {seq: ++seq}
}
