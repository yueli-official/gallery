<script setup lang="ts">
import type { GalleryImageCard } from "~/types/gallery";

const props = withDefaults(defineProps<{
  items: GalleryImageCard[];
  priority?: boolean;
  headingLevel?: "h2" | "h3";
  ranked?: boolean;
  sequenceLabel?: string;
  density?: "compact" | "regular" | "large";
  view?: "grid" | "masonry" | "related" | "flow";
}>(), { view: "masonry" });
const navigation = useGalleryViewerNavigation();
function open(event: MouseEvent, image: GalleryImageCard) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return;
  if (props.sequenceLabel) {
    navigation.value = galleryGroup(props.sequenceLabel, props.items, image.id);
  }
}
</script>

<template>
  <div class="gallery-image-grid" :class="['is-' + view, density, { album: !ranked && view !== 'related' }]">
    <article v-for="(image, index) in items" :key="image.id" class="gallery-image-card"
      :style="{ '--ratio': image.width / image.height }">
      <NuxtLink :to="`/images/${encodeURIComponent(image.publicId)}`" class="gallery-image-link"
        @click.capture="open($event, image)">
        <div class="print" :style="{ backgroundColor: view === 'grid' ? undefined : image.dominantColor }">
          <img v-bind="galleryImageSources(image, 'masonry', Boolean(priority && index < 6))"
            :alt="image.altText || image.title" :width="image.width" :height="image.height" />
          <span v-if="ranked" class="image-rank" :class="{ 'is-podium': index < 3 }">
            {{ String(index + 1).padStart(2, "0") }}
          </span>
        </div>
        <div class="image-caption">
          <component :is="props.headingLevel || 'h2'">{{ image.title }}</component>
          <p><span v-if="image.primaryCategory">{{ image.primaryCategory }}</span>
            <span class="dimensions">{{ image.width }} × {{ image.height }}</span>
          </p>
        </div>
      </NuxtLink>
      <GalleryFavoriteButton inline :image-id="image.id" :title="image.title" />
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
.is-grid:not(.album) img { aspect-ratio: 4/3; object-fit: contain; }
.is-related img { aspect-ratio: 4/3; object-fit: cover; }
.image-caption { padding: .65rem 2.2rem 0 0; }
.image-caption h2, .image-caption h3 {
  font-size: .91rem;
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
.album.is-grid { display: flex; flex-wrap: wrap; --row-height: clamp(13rem, 16vw, 21rem); }
.album.is-grid.compact { --row-height: clamp(8rem, 10.5vw, 12rem); --gap: .5rem; }
.album.is-grid.large { --row-height: clamp(20rem, 28vw, 34rem); }
.album.is-grid .gallery-image-card {
  flex: var(--ratio) 1 calc(var(--ratio) * var(--row-height));
  max-width: min(100%, calc(var(--row-height) * max(1, var(--ratio)) * 1.6));
}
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
  .album .image-caption { padding-block: .55rem; }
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
  .compact .image-caption { padding-top: .75rem; padding-bottom: .55rem; }
  .is-grid.large { grid-template-columns: 1fr; }
  .is-masonry.large { columns: 1; }
  .album.is-grid { --row-height: 32vw; }
  .album.is-grid.compact { --row-height: 21vw; }
  .album.is-grid.large .gallery-image-card { flex: 0 0 100%; max-width: none; }
  .album.is-grid .gallery-image-card { min-width: min(26vw,100%); }
  .image-caption { padding-top: .5rem; }
  .image-caption h2, .image-caption h3 { font-size: .77rem; }
  .image-caption p { font-size: .66rem; gap: .35rem; }
  .image-caption p span:first-child:not(:only-child) { display: none; }
}
</style>
