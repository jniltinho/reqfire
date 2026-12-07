<script setup>
// A JSON value as an indented tree whose objects and arrays fold.
import { computed } from 'vue'

const props = defineProps({
  value: { default: null },
  name: { type: String, default: '' },
  depth: { type: Number, default: 0 },
  last: Boolean,
})
const kind = computed(() =>
  Array.isArray(props.value) ? 'array' : props.value !== null && typeof props.value === 'object' ? 'object' : 'leaf',
)
const entries = computed(() => (kind.value === 'array' ? props.value.map((v, i) => [String(i), v]) : Object.entries(props.value || {})))
const leaf = computed(() => JSON.stringify(props.value))
const leafClass = computed(() => {
  const v = props.value
  return v === null ? 'jt-null' : typeof v === 'string' ? 'jt-str' : typeof v === 'number' ? 'jt-num' : 'jt-bool'
})
const open = props.depth < 3
</script>

<template>
  <div class="jt">
    <template v-if="kind === 'leaf'">
      <span v-if="name" class="jt-key">"{{ name }}": </span><span :class="leafClass">{{ leaf }}</span
      ><span v-if="!last">,</span>
    </template>
    <details v-else :open="open">
      <summary>
        <span v-if="name" class="jt-key">"{{ name }}": </span>{{ kind === 'array' ? '[' : '{' }}
        <span class="jt-count">{{ entries.length }}</span>
      </summary>
      <div class="jt-kids">
        <JsonTree
          v-for="([k, v], i) in entries"
          :key="k"
          :value="v"
          :name="kind === 'object' ? k : ''"
          :depth="depth + 1"
          :last="i === entries.length - 1"
        />
      </div>
      <span>{{ kind === 'array' ? ']' : '}' }}</span
      ><span v-if="!last">,</span>
    </details>
  </div>
</template>

<style scoped>
.jt {
  font-family: var(--font-mono, monospace);
  font-size: 12px;
  line-height: 1.55;
}
.jt summary {
  cursor: pointer;
  list-style: none;
}
.jt summary::-webkit-details-marker {
  display: none;
}
.jt summary::before {
  content: '▸ ';
  color: var(--color-fg-muted);
}
.jt details[open] > summary::before {
  content: '▾ ';
}
.jt details:not([open]) > summary::after {
  content: ' … ' attr(data-close);
}
.jt-kids {
  padding-left: 16px;
  border-left: 1px dotted var(--color-line);
  margin-left: 4px;
}
.jt-key {
  color: var(--json-key, var(--color-accent));
}
.jt-str {
  color: var(--json-str, var(--color-ok, #2a7));
}
.jt-num {
  color: var(--json-num, var(--color-warn, #b70));
}
.jt-bool {
  color: var(--json-bool, var(--color-err, #c33));
}
.jt-null {
  color: var(--json-null, var(--color-err, #c33));
}
.jt-count {
  font-size: 10px;
  color: var(--color-fg-muted);
  margin-left: 4px;
}
</style>
