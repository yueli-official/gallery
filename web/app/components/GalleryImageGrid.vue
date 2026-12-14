<script setup lang="ts">
import type { GalleryImageCard } from "~/types/gallery";

const props = withDefaults(defineProps<{
  items: GalleryImageCard[];
  priority?: boolean;
  headingLevel?: "h2" | "h3";
  ranked?: boolean;
  favorites?: boolean;
  removing?: string;
  loading?: boolean;
  sequenceLabel?: string;
  density?: "compact" | "regular" | "large";
  view?: "grid" | "masonry" | "related" | "flow";
}>(), { view: "masonry" });
const emit = defineEmits<{
  remove: [imageId: string];
  related: [image: GalleryImageCard];
}>();
const navigation = useGalleryViewerNavigation();
function open(event: MouseEvent, image: GalleryImageCard) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return;
  if (props.view === "related") {
    event.preventDefault();
    emit("related", image);
  } else if (props.sequenceLabel) {
    navigation.value = galleryGroup(props.sequenceLabel, props.items, image.id);
  }
}
</script>

<template>
  <div class="gallery-image-grid" :class="['is-' + view, density, { album: !ranked && view !== 'related' }]">
    <template v-if="loading">
      <div v-for="i in 12" :key="i" class="gallery-image-card" aria-hidden="true">
        <USkeleton class="print" />
        <div class="image-caption">
          <USkeleton class="w-2/3 h-[1.5em]" />
          <p v-if="ranked"><span class="w-1/2 h-[1.5em]" /></p>
        </div>
      </div>
    </template>
    <article v-for="(image, index) in items" :key="image.id" class="gallery-image-card"
      :style="view === 'flow' ? { '--ratio': image.width / image.height } : undefined">
      <NuxtLink :to="`/images/${encodeURIComponent(image.publicId)}`" class="gallery-image-link"
        @click.capture="open($event, image)">
        <div class="print" :style="{ backgroundColor: view === 'grid' || view === 'related' ? undefined : image.dominantColor }">
          <img v-bind="galleryImageSources(image, 'masonry', Boolean(priority && index < 6))"
            :alt="image.altText || image.title" :width="image.width" :height="image.height" />
          <span v-if="ranked" class="image-rank" :class="{ 'is-podium': index < 3 }">
            {{ String(index + 1).padStart(2, "0") }}
          </span>
        </div>
        <div class="image-caption">
          <component :is="props.headingLevel || 'h2'">{{ image.title }}</component>
          <p><span v-if="image.primaryCategory">{{ image.primaryCategory }}</span>
            <span v-if="favorites" class="dimensions">♥ {{ compactMetric(image.metrics.favorites) }}</span>
            <span v-else class="dimensions">{{ image.width }} × {{ image.height }}</span>
          </p>
        </div>
      </NuxtLink>
      <GalleryFavoriteButton inline :image-id="image.id" :title="image.title" :removable="favorites"
        :disabled="!!removing" @remove="emit('remove', image.id)" />
    </article>
  </div>
</template>

<style scoped>
.gallery-image-grid {
  --gap: clamp(.9rem, 1.5vw, 1.6rem);
  --row-height: clamp(14rem, 18vw, 20rem);
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(var(--cell, 15rem), 100%), 1fr));
  align-items: start;
  gap: 2rem var(--gap);
}
.is-masonry { display: block; columns: var(--cell, 16rem); }
.compact { --cell: 10.5rem; --gap: .65rem; row-gap: 1.1rem; }
.large { --cell: 23rem; --gap: 1.8rem; }
.is-masonry .gallery-image-card { break-inside: avoid; margin-bottom: 1.35rem; }
.is-flow { display: flex; flex-wrap: wrap; }
.is-flow .gallery-image-card {
  flex: var(--ratio) 1 calc(var(--ratio) * var(--row-height));
  min-width: min(9.5rem, 100%);
  max-width: min(100%, calc(var(--row-height) * max(1, var(--ratio)) * 1.6));
}
.gallery-image-card { position: relative; min-width: 0; }
.gallery-image-link { display: block; border-radius: .12rem; }
.print {
  position: relative;
  overflow: hidden;
  border-radius: .12rem;
  background: var(--gallery-viewer-canvas);
}
.print img { display: block; width: 100%; height: auto; transition: transform .35s ease; }
.is-grid .print, .gallery-image-card > .print { aspect-ratio: 3 / 4; }
.is-grid:not(.album) .print { aspect-ratio: 4 / 3; }
.is-grid .print img { height: 100%; object-fit: contain; }
.is-related .print { aspect-ratio: 4 / 3; background: var(--gallery-viewer-canvas); }
.is-related .print img { height: 100%; object-fit: contain; }
.image-caption { padding: .65rem 2.2rem 0 0; font-size: .91rem; }
.image-caption h2, .image-caption h3 {
  font-size: inherit;
  font-weight: 600;
  line-height: 1.5;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.image-caption p {
  display: flex;
  align-items: baseline;
  gap: .65rem;
  color: var(--gallery-muted);
  margin-top: .15rem;
  font-size: .76rem;
}
.image-caption p span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.dimensions { font-variant-numeric: tabular-nums; }
.image-rank {
  position: absolute;
  top: .6rem;
  left: .6rem;
  padding: .25rem .5rem;
  border-radius: .3rem;
  color: white;
  background: #101117bc;
  font: 600 .75rem var(--font-mono);
}
.image-rank.is-podium { background: var(--gallery-accent); color: var(--gallery-on-accent); }
.album { --gap: clamp(.45rem, .9vw, .95rem); row-gap: var(--gap); }
.album.is-grid.compact { --gap: .5rem; }
.album.is-masonry .gallery-image-card { margin-bottom: var(--gap); }
@media (hover:hover) and (pointer:fine) {
  .album .image-caption {
    position: absolute;
    inset: auto 0 0;
    padding: 2.75rem 2.7rem .8rem .85rem;
    color: #fff;
    background: linear-gradient(transparent,#090a0dcb);
    pointer-events: none;
  }
  .album .image-caption p { color: #ffffffe0; }
  .album .gallery-favorite-button.is-inline { inset: auto .32rem .6rem auto; color: white; }
  .album .gallery-favorite-button.is-inline:is(:hover,.is-saved) { background: #0006; color: var(--gallery-mark); }
  .album .gallery-image-card :is(.image-caption,.gallery-favorite-button) { opacity: 0; transition: opacity .18s ease; }
  .album .gallery-image-card:is(:hover,:focus-within) :is(.image-caption,.gallery-favorite-button) { opacity: 1; }
}
@media (hover:none), (pointer:coarse) {
  .album .image-caption p { display: none; }
  .album .image-caption { display: flex; align-items: center; height: 2.5rem; padding: 0 2.5rem 0 0; }
  .album .gallery-favorite-button.is-inline { inset: auto 0 0 auto; width: 2.5rem; height: 2.5rem; }
}
.is-related { grid-template-columns: repeat(4,minmax(0,1fr)); }
@container gallery-related (max-width:51.99rem){.is-related{grid-template-columns:repeat(3,minmax(0,1fr))}}
@container gallery-related (max-width:35.99rem){.is-related{grid-template-columns:repeat(2,minmax(0,1fr))}}
@container gallery-related (min-width:66rem){.is-related{grid-template-columns:repeat(6,minmax(0,1fr))}}
@media (max-width: 700px) {
  .gallery-image-grid { --gap: .75rem; row-gap: 1.1rem; }
  .is-grid, .is-flow { display: grid; grid-template-columns: repeat(2, minmax(0,1fr)); }
  .is-flow .gallery-image-card { min-width: 0; max-width: none; }
  .is-flow .gallery-image-card:nth-child(3n + 1) { grid-column: 1 / -1; }
  .is-masonry { columns: 2; }
  .is-grid.compact { grid-template-columns: repeat(3,minmax(0,1fr)); }
  .is-masonry.compact { columns: 3; }
  .compact { --gap: .4rem; }
  .compact .image-caption p { display: none; }
  .is-grid.large { grid-template-columns: 1fr; }
  .is-masonry.large { columns: 1; }
  .image-caption { padding-top: .5rem; font-size: .77rem; }
  .image-caption p { font-size: .66rem; gap: .35rem; }
  .image-caption p span:first-child:not(:only-child) { display: none; }
}
</style>
