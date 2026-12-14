<script setup lang="ts">
import type { GalleryImageCard } from "~/types/gallery";

const props = defineProps<{ items: GalleryImageCard[]; selected: number; shuffled: boolean }>();
const emit = defineEmits<{ select: [index: number]; shuffle: [] }>();
const current = computed(() => props.items[props.selected]!);
const navigation = useGalleryViewerNavigation();
function openImage() {
  navigation.value = galleryGroup(props.shuffled ? "随机画选" : "今日画选", props.items, current.value.id);
}
const pad = (index: number) => String(index).padStart(2, "0");
const pointer = ref<{ id: number; x: number; y: number }>();
const offset = ref(0);
const film = useTemplateRef<HTMLElement>("film");
let swiped = false;

watch(() => props.selected, async () => {
  if (!film.value?.contains(document.activeElement)) return;
  await nextTick();
  film.value?.querySelector<HTMLAnchorElement>(".open-print")?.focus({ preventScroll: true });
});

function step(distance: number) {
  const count = props.items.length;
  if (count > 1) emit("select", (props.selected + distance + count) % count);
}

// Size each print from its own aspect ratio. The two neighbors touch the
// same outside margin regardless of which image is at the center.
const prints = computed(() => {
  const count = props.items.length;
  const at = (distance: number) => props.items[(props.selected + distance + count) % count]!;
  function width(distance: number) {
    const item = at(distance);
    const scale = distance === 0 ? 1 : Math.abs(distance) === 1 ? .84 : .72;
    return `min(var(--limit), var(--height) * ${scale * item.width / item.height})`;
  }
  const first = -Math.min(2, Math.floor((count - 1) / 2));
  const last = Math.min(2, Math.floor(count / 2));
  return Array.from({ length: last - first + 1 }, (_, index) => {
    const distance = first + index;
    const sign = Math.sign(distance);
    const size = width(distance);
    const between = Math.abs(distance) === 2 ? ` + ${width(sign)} + var(--gap)` : "";
    const x = distance === 0 ? "0px" : `calc(${sign} * (${width(0)} / 2 + var(--gap) + ${size} / 2${between}))`;
    return { image: at(distance), distance, style: { "--width": size, "--x": x } };
  });
});

function begin(event: PointerEvent) {
  swiped = false;
  if (!event.isPrimary || event.button !== 0 || props.items.length < 2) return;
  pointer.value = { id: event.pointerId, x: event.clientX, y: event.clientY };
}

function move(event: PointerEvent) {
  const start = pointer.value;
  if (!start || start.id !== event.pointerId) return;
  const delta = event.clientX - start.x;
  if (!swiped && Math.abs(delta) > 8 && Math.abs(delta) > Math.abs(event.clientY - start.y)) {
    swiped = true;
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
  }
  if (swiped) offset.value = delta;
}

function finish(event: PointerEvent) {
  if (event.pointerId !== pointer.value?.id) return;
  if (event.type === "pointerup" && Math.abs(offset.value) > 48) step(offset.value > 0 ? -1 : 1);
  offset.value = 0;
  pointer.value = undefined;
}

function preventSwipeClick(event: MouseEvent) {
  if (!swiped || event.detail === 0) return;
  event.preventDefault();
  event.stopPropagation();
}
</script>

<template>
  <section class="reel" aria-labelledby="reel-label" aria-roledescription="轮播"
    @keydown.left.prevent="step(-1)" @keydown.right.prevent="step(1)">
    <h2 class="sr-only" id="reel-label">{{ shuffled ? "随机画选" : "今日画选" }}</h2>
    <div ref="film" class="film" :class="{ dragging: offset }"
      :style="{ '--aspect': current.width / current.height, '--drag': offset + 'px' }"
      @pointerdown="begin" @pointermove="move" @pointerup="finish" @pointercancel="finish"
      @click.capture="preventSwipeClick" @dragstart.prevent>
      <div v-for="print in prints" :key="print.image.id" class="frame"
        :class="{ centered: !print.distance }" :style="print.style">
        <img v-bind="galleryImageSources(print.image, 'masonry', !print.distance)"
          sizes="(max-width: 700px) 86vw, 66vw" :draggable="false" :width="print.image.width" :height="print.image.height"
          :alt="!print.distance ? print.image.altText || print.image.title : ''">
        <NuxtLink v-if="!print.distance" class="open-print" :to="'/images/' + print.image.publicId" @click="openImage"
          :aria-label="'查看大图：' + print.image.title" />
        <button v-else type="button" tabindex="-1" :aria-label="'切换到' + print.image.title"
          @click="step(print.distance)" />
      </div>
    </div>
    <div class="legend">
      <div class="caption" aria-live="polite" aria-atomic="true">
        <h3><NuxtLink :to="'/images/' + current.publicId" @click="openImage">{{ current.title }}</NuxtLink></h3>
        <div class="facts">
          <NuxtLink v-if="current.primaryCategory" :to="{ path: '/images', query: { categories: current.primaryCategorySlug } }">
            {{ current.primaryCategory }}
          </NuxtLink>
          <span>{{ current.width }} × {{ current.height }}</span>
        </div>
      </div>
      <div v-if="items.length > 1" class="arrows">
        <button type="button" aria-label="上一张预览" @click="step(-1)"><UIcon name="i-tabler-arrow-left" /></button>
        <div class="positions" role="group" aria-label="切换预览">
          <button v-for="(item, i) of items" :key="item.id" type="button" :aria-label="'预览：' + item.title"
            :aria-pressed="i === selected" @click="emit('select', i)" />
        </div>
        <span class="compact-position">{{ pad(selected + 1) }} / {{ pad(items.length) }}</span>
        <button type="button" aria-label="下一张预览" @click="step(1)"><UIcon name="i-tabler-arrow-right" /></button>
      </div>
      <button type="button" class="shuffle" @click="emit('shuffle')">
        <UIcon name="i-tabler-arrows-shuffle" />换一组
      </button>
    </div>
  </section>
</template>

<style scoped>
.reel { padding-bottom: clamp(.85rem, 1.6vw, 1.8rem); }
.legend {
  margin-inline: var(--gallery-inset);
  padding-top: 1.2rem;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  align-items: center;
  gap: 1rem;
}
.shuffle, .positions, .arrows, .facts { display: flex; align-items: center; }
.shuffle { justify-self: end; grid-column: 3; gap: .45rem; min-height: 2.35rem; font-size: .84rem; }
.shuffle .iconify { font-size: 1.1rem; }
.shuffle:hover, .caption a:hover { color: var(--gallery-accent); }
.positions button { display: grid; width: 1.65rem; height: 2.4rem; place-items: center; }
.positions button::before {
  content: "";
  width: 1.25rem;
  height: 2px;
  background: var(--gallery-ink);
  opacity: .2;
  transition: opacity .18s;
}
.positions button:hover::before { opacity: .65; }
.positions [aria-pressed="true"]::before {
  height: 4px;
  opacity: 1;
  background: var(--gallery-mark);
  border-bottom: 1px solid var(--gallery-accent);
}
.film {
  --gap: clamp(.85rem,1.45vw,2rem);
  --limit: 68vw;
  --height: min(52svh, 40vw, 45rem, var(--limit) / var(--aspect));
  position: relative;
  height: var(--height);
  overflow: clip;
  touch-action: pan-y pinch-zoom;
  user-select: none;
  transition: height .38s ease;
}
.frame {
  position: absolute;
  left: 50%;
  top: 50%;
  width: var(--width);
  transform: translate(calc(-50% + var(--x) + var(--drag)), -50%);
  transition: transform .42s cubic-bezier(.2,.72,.24,1), width .42s cubic-bezier(.2,.72,.24,1);
}
.dragging .frame { transition: none; }
.frame img { width: 100%; display: block; height: auto; pointer-events: none; }
.frame button, .frame .open-print { position: absolute; inset: 0; width: 100%; }
.frame .open-print { cursor: zoom-in; }
.frame button { background-color: color-mix(in srgb, var(--gallery-canvas) 11%, transparent); transition: background-color .25s; }
.frame button:hover { background: transparent; }
.frame .open-print:focus-visible { outline-offset: -4px; }
.dragging :is(.open-print, button) { cursor: grabbing; }
.caption { min-width: 0; }
.caption h3 {
  font: 600 clamp(1.08rem,1.55vw,1.5rem)/1.45 var(--gallery-serif);
  letter-spacing: .045em;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.facts { gap: .8rem; font-size: .79rem; color: var(--gallery-muted); margin-top: .32rem; }
.facts span { flex-shrink: 0; font-variant-numeric: tabular-nums; }
.facts a { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.facts a + span { padding-left: .8rem; border-left: 1px solid var(--gallery-line); }
.compact-position { display: none; }
.arrows { gap: 1rem; }
.arrows > button {
  display: grid;
  place-items: center;
  border: 1px solid var(--gallery-line);
  width: 2.45rem;
  height: 2.45rem;
  font-size: 1.15rem;
  border-radius: 50%;
}
.arrows > button:hover { border-color: var(--gallery-ink); background: var(--gallery-ink); color: var(--gallery-canvas); }
@media (max-width: 700px) {
  .film { --gap: .62rem; --limit: 86vw; --height: min(59svh, var(--limit) / var(--aspect)); }
  .legend { grid-template-columns: minmax(0, 1fr) auto auto; gap: .7rem; padding-top: .85rem; }
  .shuffle { font-size: .78rem; gap: .3rem; }
  .caption h3 { font-size: 1rem; }
  .facts { font-size: .7rem; gap: .45rem; }
  .facts a + span { padding-left: .45rem; }
  .arrows { gap: .45rem; }
  .positions { display: none; }
  .compact-position { display: block; font: .73rem var(--font-mono); }
}
@media (max-width: 540px) {
  .legend { grid-template-columns: minmax(0, 1fr) auto; gap: .3rem .5rem; }
  .arrows { grid-row: 1; grid-column: 2; }
  .shuffle { grid-row: 2; grid-column: 2; min-height: 2rem; }
  .caption { grid-row: 1 / 3; }
  .caption h3 { font-size: 1.1rem; }
}
</style>
