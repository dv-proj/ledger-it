import {formatScaled, parseScaled} from '@/format/scaled'

// Ставка вклада в API - целое в сотых долях процента (10,25 % = 1025): перевод только целочисленный, без плавающей точки
const RATE_DENOM = 100
export const RATE_DIGITS = 2

/** Ставка из API (сотые доли процента) -> текст в процентах с разделителем БД: "1025" -> "10,25". */
export const rateText = (hundredths: string, separator: string): string => formatScaled(hundredths, RATE_DENOM, separator)

/** Текст ставки в процентах -> сотые доли процента для API: "10,25" -> "1025"; пустой текст - "0". */
export const rateValue = (text: string, separator: string): string => parseScaled(text, RATE_DENOM, separator)
