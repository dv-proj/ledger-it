import {computed, ref, watch} from 'vue'
import type {Currency} from '@/api/gen/common'
import {exchangeRateService} from '@/api/rpc'
import {formatScaled, parseScaled, scaledDigits} from '@/format/scaled'

/**
 * Две суммы в шапке документа (закупка, продажа, складской журнал): сумма строк в валюте документа H (только чтение) и сумма во второй
 * валюте X (вводится, только если X != H). Курс документа = вторая сумма / сумма строк:
 * - при вводе (смене H или X) вторая сумма инициализируется по курсу справочника ResolveRate(H, X, дата документа); курса нет - 0;
 * - при правке строк вторая сумма пересчитывается по курсу документа;
 * - при ручной правке второй суммы меняется курс документа.
 * Суммы - целые в минимальных единицах, арифметика только на BigInt.
 */

/** round(value * num / den) с округлением половины от нуля; den = 0 дает 0. */
export function mulDivRound(value: bigint, num: bigint, den: bigint): bigint {
  if (den === 0n) return 0n
  let n = value * num
  let d = den
  if (d < 0n) {
    n = -n
    d = -d
  }
  const negative = n < 0n
  const abs = negative ? -n : n
  let q = abs / d
  if ((abs % d) * 2n >= d) q += 1n
  return negative ? -q : q
}

// Курс документа: вторая сумма = сумма строк * num / den
export interface DocRate {
  num: bigint
  den: bigint
}

/** Вторая сумма по курсу документа; курса нет - 0. */
export const secondByRate = (linesSum: bigint, rate: DocRate | undefined): bigint => (rate ? mulDivRound(linesSum, rate.num, rate.den) : 0n)

const toBig = (raw: string): bigint => (/^-?\d+$/.test(raw) ? BigInt(raw) : 0n)

export interface TwoSumsOptions {
  // Валюта документа H (валюта сумм строк) и вторая валюта X; undefined - не определена
  primary: () => Currency | undefined
  second: () => Currency | undefined
  // Сумма строк в минимальных единицах H (строка int64)
  linesSum: () => string
  // Момент документа YYYYMMDDhhmmss; undefined - текущий момент
  dateTime: () => string | undefined
  // false - документ только для просмотра: значения не пересчитываются
  editable: () => boolean
  decimalSeparator: () => string
  onError: (err: unknown) => void
}

export function useTwoSums(opts: TwoSumsOptions) {
  // Текст второй суммы в поле ввода (в целых единицах X)
  const text = ref('')
  let rate: DocRate | undefined
  // Пара H|X, для которой установлен курс документа: смена пары - повторная инициализация из справочника
  let rateKey = ''
  let seq = 0

  const visible = computed(() => {
    const h = opts.primary()
    const x = opts.second()
    return !!h && !!x && h.id !== x.id
  })
  const denom = (): number => opts.second()?.denom ?? 1
  const digits = computed(() => scaledDigits(opts.second()?.denom ?? 100))
  const keyOf = (): string | undefined => {
    const h = opts.primary()
    const x = opts.second()
    return h && x ? `${h.id}|${x.id}` : undefined
  }

  const show = (minor: bigint): void => void (text.value = formatScaled(minor.toString(), denom(), opts.decimalSeparator()))
  const recompute = (): void => show(secondByRate(toBig(opts.linesSum()), rate))

  /** Курс документа из справочника на дату документа и пересчет второй суммы (асинхронно; устаревший ответ отбрасывается). */
  async function init(): Promise<void> {
    const h = opts.primary()
    const x = opts.second()
    if (!h || !x || h.id === x.id || !opts.editable()) return
    const mine = ++seq
    try {
      const res = await exchangeRateService.resolveRate({from_currency_id: h.id, to_currency_id: x.id, date_time: opts.dateTime() ?? '0'})
      if (mine !== seq || opts.primary()?.id !== h.id || opts.second()?.id !== x.id) return
      rate = res.found && toBig(res.from_amount) !== 0n ? {num: toBig(res.to_amount), den: toBig(res.from_amount)} : undefined
      recompute()
    } catch (err) {
      if (mine === seq) opts.onError(err)
    }
  }

  /** Ручная правка второй суммы: курс документа = вторая сумма / сумма строк (при нулевой сумме строк курс прежний). */
  function set(value: string): void {
    text.value = value
    // ответ справочника, запрошенный раньше, не затирает введенное значение
    seq++
    const lines = toBig(opts.linesSum())
    if (lines !== 0n) rate = {num: toBig(parseScaled(value, denom(), opts.decimalSeparator())), den: lines}
  }

  /**
   * Значения сохраненного документа: курс - из его сумм. Если курс из них не получить (нулевые суммы), он берется из справочника.
   * primaryId/secondId - валюты документа (пара, для которой установлен курс).
   */
  function load(secondMinor: string, linesMinor: string, primaryId: string, secondId: string): void {
    seq++
    rateKey = `${primaryId}|${secondId}`
    const s = toBig(secondMinor)
    const l = toBig(linesMinor)
    rate = s !== 0n && l !== 0n ? {num: s, den: l} : undefined
    text.value = secondId === '' ? '' : formatScaled(s.toString(), denom(), opts.decimalSeparator())
    if (!rate) void init()
  }

  /** Вторая сумма для отправки: введенная, если вторая валюта отличается; иначе сумма строк (backend вычисляет ее сам). */
  const minor = (): string => (visible.value ? parseScaled(text.value, denom(), opts.decimalSeparator()) : opts.linesSum())

  watch(() => keyOf(), (key) => {
    // неполная пара (валюта еще не известна) курс не сбрасывает
    if (key === undefined || key === rateKey) return
    rateKey = key
    void init()
  })
  watch(() => opts.linesSum(), () => {
    if (opts.editable() && visible.value) recompute()
  })

  return {text, visible, digits, set, load, init, minor}
}
