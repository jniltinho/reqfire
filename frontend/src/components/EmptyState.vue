<script setup>
// Standard empty state: an icon, one sentence and, optionally, the action that fills the list.
defineProps({ icon: { type: [Object, Function], default: null }, text: { type: String, required: true } })
</script>

<template>
  <div class="empty">
    <component :is="icon" v-if="icon" :size="26" aria-hidden="true" />
    <p>{{ text }}</p>
    <slot />
  </div>
</template>
