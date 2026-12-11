<script setup lang="ts">
import type { ScrollAreaRootProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { computed, ref } from 'vue'
import { ScrollAreaCorner, ScrollAreaRoot, ScrollAreaViewport } from 'reka-ui'
import { cn } from '@/lib/utils'
import ScrollBar from './ScrollBar.vue'

const props = defineProps<
  ScrollAreaRootProps & {
    class?: HTMLAttributes['class']
    viewportClass?: HTMLAttributes['class']
  }
>()

const viewportRef = ref<InstanceType<typeof ScrollAreaViewport> | null>(null)

const viewportEl = computed<HTMLElement | null>(() => {
  const el = viewportRef.value?.viewportElement
  return el instanceof HTMLElement ? el : null
})

defineExpose({
  viewportEl,
})
</script>

<template>
  <ScrollAreaRoot
    data-slot="scroll-area"
    :type="props.type"
    :dir="props.dir"
    :scroll-hide-delay="props.scrollHideDelay"
    :class="cn('relative overflow-hidden', props.class)"
  >
    <ScrollAreaViewport
      ref="viewportRef"
      data-slot="scroll-area-viewport"
      :class="cn('size-full rounded-[inherit] outline-none', props.viewportClass)"
    >
      <slot />
    </ScrollAreaViewport>
    <ScrollBar />
    <ScrollAreaCorner />
  </ScrollAreaRoot>
</template>
