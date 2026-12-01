<script setup lang="ts">
import {onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {BarChart, LineChart, PieChart, SankeyChart, SunburstChart, TreemapChart} from 'echarts/charts'
import {GridComponent, LegendComponent, TooltipComponent} from 'echarts/components'
import {type EChartsCoreOption, type EChartsType, init, use} from 'echarts/core'
import {SVGRenderer} from 'echarts/renderers'
import {useTabActive} from '@/tabs/active'

// Тонкая обертка над ECharts: создание, замена опций, подгонка размера под контейнер, освобождение.
// Подключаются только нужные части библиотеки (новый вид диаграммы добавляет свой модуль в use).
use([SunburstChart, PieChart, BarChart, LineChart, SankeyChart, TreemapChart, TooltipComponent, LegendComponent, GridComponent, SVGRenderer])

const props = defineProps<{
  option: EChartsCoreOption
  ariaLabel?: string
}>()

const el = ref<HTMLDivElement | null>(null)
let chart: EChartsType | undefined
let observer: ResizeObserver | undefined

onMounted(() => {
  if (!el.value) return
  chart = init(el.value, undefined, {renderer: 'svg'})
  chart.setOption(props.option, {notMerge: true})
  observer = new ResizeObserver(() => chart?.resize())
  observer.observe(el.value)
})

// Новые данные или тема - опции заменяются целиком
watch(() => props.option, (option) => chart?.setOption(option, {notMerge: true}))

// Сохраняемая вкладка показана снова: размер подгоняется под контейнер (окно могло измениться, пока она была скрыта)
const tabActive = useTabActive()
watch(tabActive, (shown) => {
  if (shown) chart?.resize()
})

onBeforeUnmount(() => {
  observer?.disconnect()
  observer = undefined
  chart?.dispose()
  chart = undefined
})
</script>

<template>
  <div ref="el" class="echart" role="img" :aria-label="ariaLabel"/>
</template>

<style scoped>
.echart { width: 100%; height: 100%; min-height: 0; }
</style>
