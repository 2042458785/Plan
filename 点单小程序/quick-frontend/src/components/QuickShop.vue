<script setup lang="ts">
import { ref } from 'vue';
import Icon from '@/components/Icon.vue';
import { assetUrl } from '@/config';
import { mediaThumbnail } from '@/utils/productImages';
import type { Product, ShopSetting } from '@/types/catalog';

defineProps<{
  categories: string[];
  category: string;
  products: Product[];
  settings: ShopSetting;
  count: number;
  search?: string;
  sort?: string;
}>();

const emit = defineEmits<{
  selectCategory: [name: string];
  'update:search': [value: string];
  'update:sort': [value: string];
  viewProduct: [product: Product];
  openBag: [];
  openOrders: [];
}>();

const catalog = ref<HTMLElement | null>(null);
const quickHome = import.meta.env.BASE_URL;
const price = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 2 });

function scrollToCatalog() {
  const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  catalog.value?.scrollIntoView({ behavior: reducedMotion ? 'auto' : 'smooth', block: 'start' });
}

function selectCategory(name: string) {
  emit('selectCategory', name);
  if (catalog.value && catalog.value.getBoundingClientRect().top < 0) scrollToCatalog();
}
</script>

<template>
  <div class="quick-shop">
    <header class="quick-header">
      <div class="quick-brand">
        <span class="quick-monogram" aria-hidden="true">S</span>
        <div class="quick-brand-copy">
          <h1 class="quick-wordmark">
            <a :href="quickHome">{{ settings.name }}</a>
          </h1>
        </div>
      </div>
      <div class="quick-actions">
        <button type="button" aria-label="我的账号与预约" @click="emit('openOrders')">
          <Icon name="user" :size="20" />
        </button>
        <button type="button" class="quick-bag" aria-label="打开购物袋" @click="emit('openBag')">
          <Icon name="bag" :size="21" />
          <span v-if="count" class="quick-bag-count">{{ count }}</span>
        </button>
      </div>
    </header>

    <main class="quick-main">
      <div v-if="!settings.open" class="quick-paused-banner">
        当前店铺暂未开放预约，可先浏览商品或加入购物袋。
      </div>
      <section
        ref="catalog"
        class="quick-catalog"
        :class="{ 'quick-catalog-empty': categories.length <= 1 }"
        aria-label="商品分类和列表"
      >
        <nav v-if="categories.length > 1" class="quick-sidebar" aria-label="商品分类">
          <button
            v-for="name in categories"
            :key="name"
            type="button"
            :aria-pressed="category === name"
            @click="selectCategory(name)"
          >
            {{ name }}
          </button>
        </nav>

        <div class="quick-listing">
          <div class="quick-listing-heading">
            <h2>{{ category }}</h2>
            <span class="quick-total" aria-live="polite">{{ products.length }} 件商品</span>
          </div>
          <div class="quick-toolbar">
            <label class="quick-search-box">
              <Icon name="search" :size="15" />
              <input
                :value="search || ''"
                type="search"
                placeholder="搜索商品名称或关键词"
                aria-label="搜索商品"
                @input="emit('update:search', ($event.target as HTMLInputElement).value)"
              />
              <button
                v-if="search"
                type="button"
                class="quick-search-clear"
                aria-label="清除搜索"
                @click="emit('update:search', '')"
              >
                <Icon name="close" :size="12" />
              </button>
            </label>
            <div class="quick-sort-group" role="group" aria-label="商品排序">
              <button
                v-for="opt in [
                  { value: 'curated', label: '推荐' },
                  { value: 'low', label: '价格↑' },
                  { value: 'high', label: '价格↓' }
                ]"
                :key="opt.value"
                type="button"
                :aria-pressed="(sort || 'curated') === opt.value"
                @click="emit('update:sort', opt.value)"
              >
                {{ opt.label }}
              </button>
            </div>
          </div>

          <div v-if="products.length" :key="category + ':' + (sort || 'curated')" class="quick-grid">
            <button
              v-for="product in products"
              :key="product.id"
              type="button"
              class="quick-product"
              :aria-label="'查看' + product.name"
              @click="emit('viewProduct', product)"
            >
              <div class="quick-product-photo">
                <img
                  :src="assetUrl(mediaThumbnail(product.image))"
                  :alt="product.name"
                  width="640"
                  height="538"
                  loading="lazy"
                  decoding="async"
                />
                <span v-if="product.stock < 1" class="quick-product-tag">暂时售罄</span>
              </div>
              <div class="quick-product-copy">
                <h3>{{ product.name }}</h3>
                <div class="quick-product-bottom">
                  <span>¥ {{ price.format(product.price / 100) }}</span>
                  <span class="quick-product-arrow" aria-hidden="true"><Icon name="arrow" :size="16" /></span>
                </div>
              </div>
            </button>
          </div>
          <div v-else class="quick-empty">
            <Icon name="box" :size="30" />
            <p>暂无商品</p>
          </div>
        </div>
      </section>
    </main>

    <footer class="quick-footer">
      <span v-if="settings.location"><Icon name="pin" :size="16" />{{ settings.location }}</span>
      <span v-if="settings.hours"><Icon name="clock" :size="16" />{{ settings.hours }}</span>
      <span class="quick-footer-mark">{{ settings.name || '素序 SUXU' }}</span>
    </footer>
  </div>
</template>

<style scoped>
.quick-shop {
  --quick-ink: #2b3428;
  --quick-muted: #5e6053;
  --quick-line: #dedbd0;
  --quick-paper: #f8f7f2;
  --quick-surface: #fffef9;
  --quick-selected: #e8ebdf;
  --quick-serif: 'Songti SC', 'Noto Serif CJK SC', SimSun, serif;
  min-height: 100vh;
  background: var(--quick-paper);
  color: var(--quick-ink);
}

.quick-header {
  position: sticky;
  top: 0;
  z-index: 4;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  min-height: 76px;
  padding: 10px max(24px, calc((100% - 1120px) / 2));
  border-bottom: 1px solid var(--quick-line);
  background: #f8f7f2f5;
  backdrop-filter: blur(14px);
}

.quick-brand,
.quick-actions,
.quick-footer > span {
  display: flex;
  align-items: center;
}

.quick-brand {
  gap: 12px;
  min-width: 0;
}
.quick-brand-copy {
  min-width: 0;
}
.quick-brand .quick-wordmark {
  margin: 0;
  font: 600 21px/1.22 var(--quick-serif);
  letter-spacing: 0.025em;
}
.quick-wordmark a {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.quick-monogram {
  display: grid;
  place-items: center;
  flex: 0 0 42px;
  height: 42px;
  border: 1px solid #cdd3bf;
  border-radius: 50%;
  background: var(--quick-selected);
  font: 25px/1 Georgia, serif;
}

.quick-actions {
  flex-shrink: 0;
  gap: 8px;
}
.quick-actions button {
  position: relative;
  display: grid;
  place-items: center;
  width: 44px;
  height: 44px;
  padding: 0;
  border: 1px solid var(--quick-line);
  border-radius: 50%;
  background: var(--quick-surface);
  transition: background-color 0.2s ease, border-color 0.2s ease;
}
.quick-bag-count {
  position: absolute;
  top: -3px;
  right: -3px;
  min-width: 19px;
  padding: 2px 4px;
  border: 1px solid var(--quick-paper);
  border-radius: 20px;
  background: #45543d;
  color: #fff;
  font: 600 10px/1.25 system-ui, sans-serif;
}
.quick-main {
  max-width: 1168px;
  margin: auto;
  padding: 26px 24px 48px;
}

.quick-catalog {
  display: grid;
  grid-template-columns: 150px minmax(0, 1fr);
  gap: 26px;
  scroll-margin-top: 96px;
}
.quick-sidebar {
  position: sticky;
  top: 96px;
  align-self: start;
  max-height: calc(100vh - 106px);
  max-height: calc(100dvh - 106px);
  overflow: auto;
  padding: 2px 10px 4px 2px;
  border-right: 1px solid var(--quick-line);
}
.quick-sidebar button {
  position: relative;
  display: block;
  width: 100%;
  min-height: 46px;
  padding: 7px 10px 7px 13px;
  border-radius: 8px;
  color: var(--quick-muted);
  font-size: 14px;
  line-height: 1.4;
  text-align: left;
  overflow-wrap: anywhere;
  transition: background-color 0.2s ease, color 0.2s ease;
}
.quick-sidebar button + button {
  margin-top: 3px;
}
.quick-sidebar button:focus-visible {
  outline-offset: -2px;
}
.quick-sidebar button[aria-pressed='true'] {
  background: var(--quick-selected);
  color: var(--quick-ink);
  font-weight: 650;
}
.quick-sidebar button[aria-pressed='true']::before {
  position: absolute;
  inset: 12px auto 12px 3px;
  width: 2px;
  border-radius: 2px;
  background: #596c4c;
  content: '';
}
.quick-listing-heading {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  gap: 10px;
  min-height: 46px;
  margin-bottom: 12px;
}
.quick-listing-heading h2 {
  min-width: 0;
  font: 400 clamp(23px, 3vw, 34px) / 1.25 var(--quick-serif);
  overflow-wrap: anywhere;
}
.quick-total {
  color: var(--quick-muted);
  flex-shrink: 0;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.quick-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 18px;
  animation: quick-reveal 0.29s var(--motion-ease) both;
}
.quick-product {
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  padding: 0;
  border: 1px solid var(--quick-line);
  border-radius: 14px;
  background: var(--quick-surface);
  text-align: left;
  transition: border-color 0.2s ease, box-shadow 0.2s ease;
}
.quick-product-photo {
  position: relative;
  width: 100%;
  overflow: hidden;
  aspect-ratio: 1.19;
  background: #ebe7dc;
}
.quick-product-photo img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
  transition: transform 0.45s var(--motion-ease);
}
.quick-product-tag {
  position: absolute;
  top: 9px;
  left: 9px;
  max-width: calc(100% - 18px);
  padding: 4px 8px;
  border-radius: 20px;
  background: var(--quick-surface);
  color: #574d40;
  font-size: 11px;
  overflow-wrap: anywhere;
}
.quick-product-copy {
  display: grid;
  align-content: space-between;
  gap: 5px;
  flex: 1;
  width: 100%;
  padding: 11px 13px;
}
.quick-product h3 {
  font: 600 16px/1.45 var(--quick-serif);
  overflow-wrap: anywhere;
}
.quick-product-bottom {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  font-size: 15px;
  font-variant-numeric: tabular-nums;
}
.quick-product-arrow {
  display: grid;
  place-items: center;
  flex: 0 0 29px;
  height: 29px;
  border: 1px solid var(--quick-line);
  border-radius: 50%;
  background: #f1f2e9;
  color: #43563c;
  transition: background-color 0.2s ease, color 0.2s ease;
}
.quick-empty {
  display: grid;
  justify-items: center;
  gap: 12px;
  padding: 48px 12px;
  border: 1px solid var(--quick-line);
  border-radius: 14px;
  background: var(--quick-surface);
  color: var(--quick-muted);
  font-size: 14px;
}
.quick-footer {
  display: flex;
  flex-wrap: wrap;
  gap: 12px 20px;
  max-width: 1120px;
  margin: auto;
  padding: 18px 24px 30px;
  border-top: 1px solid var(--quick-line);
  color: var(--quick-muted);
  font-size: 12px;
}
.quick-footer > span {
  gap: 6px;
  min-width: 0;
  overflow-wrap: anywhere;
}
.quick-footer svg {
  flex-shrink: 0;
}
.quick-footer-mark {
  margin-left: auto;
  letter-spacing: 0.12em;
}

@media (hover: hover) {
  .quick-actions button:hover,
  .quick-sidebar button:not([aria-pressed='true']):hover {
    background: #eeeee5;
  }
  .quick-product:hover {
    border-color: #b9c2ad;
    box-shadow: 0 7px 22px #3c473111;
  }
  .quick-product:hover img {
    transform: scale(1.035);
  }
  .quick-product:hover .quick-product-arrow {
    background: #4b5e42;
    color: #fff;
  }
}

@keyframes quick-reveal {
  from {
    opacity: 0;
    transform: translateY(7px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@media (max-width: 820px) {
  .quick-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .quick-catalog {
    grid-template-columns: 126px minmax(0, 1fr);
    gap: 18px;
  }
}

@media (max-width: 560px) {
  .quick-header {
    min-height: 65px;
    padding: 7px 12px;
    gap: 8px;
  }
  .quick-brand {
    gap: 9px;
  }
  .quick-brand .quick-wordmark {
    font-size: 17px;
  }
  .quick-monogram {
    flex-basis: 34px;
    height: 34px;
    font-size: 22px;
  }
  .quick-actions {
    gap: 6px;
  }
  .quick-main {
    padding: 13px 12px 35px;
  }
  .quick-catalog {
    grid-template-columns: clamp(78px, 22vw, 104px) minmax(0, 1fr);
    gap: 10px;
    scroll-margin-top: 78px;
  }
  .quick-sidebar {
    top: 78px;
    max-height: calc(100vh - 88px);
    max-height: calc(100dvh - 88px);
    padding-right: 6px;
  }
  .quick-sidebar button {
    padding: 7px 5px 7px 9px;
    font-size: 13px;
  }
  .quick-listing-heading {
    min-height: 33px;
    gap: 6px;
    margin: 5px 0 9px;
  }
  .quick-total {
    font-size: 11px;
  }
  .quick-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 12px;
  }
  .quick-product-photo {
    aspect-ratio: 1.38;
  }
  .quick-product-copy {
    padding: 10px 12px;
  }
  .quick-footer {
    padding-inline: 12px;
  }
  .quick-footer-mark {
    margin-left: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .quick-grid {
    animation: none;
  }
  .quick-actions button,
  .quick-sidebar button,
  .quick-product,
  .quick-product-photo img,
  .quick-product-arrow {
    transition: none;
  }
  .quick-product:hover img {
    transform: none;
  }
}
.quick-catalog.quick-catalog-empty {
  grid-template-columns: minmax(0, 1fr);
}
.quick-paused-banner {
  margin-bottom: 16px;
  padding: 10px 14px;
  border: 1px solid #dfd3ba;
  border-radius: 10px;
  background: #fbf7ec;
  color: #6b5735;
  font-size: 13px;
}
.quick-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 16px;
}
.quick-search-box {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1 1 200px;
  min-height: 38px;
  padding: 0 12px;
  border: 1px solid var(--quick-line);
  border-radius: 999px;
  background: var(--quick-surface);
  color: var(--quick-muted);
  transition: border-color 0.2s ease, box-shadow 0.2s ease;
}
.quick-search-box:focus-within {
  border-color: #7c8d6f;
  box-shadow: 0 0 0 3px #45543d14;
}
.quick-search-box input {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  color: var(--quick-ink);
  font-size: 13px;
  outline: none;
}
.quick-search-clear {
  display: grid;
  place-items: center;
  width: 22px;
  height: 22px;
  border-radius: 50%;
  background: #ece8dc;
  color: var(--quick-ink);
}
.quick-sort-group {
  display: inline-flex;
  gap: 4px;
  padding: 3px;
  border: 1px solid var(--quick-line);
  border-radius: 999px;
  background: var(--quick-surface);
}
.quick-sort-group button {
  padding: 5px 11px;
  border-radius: 999px;
  font-size: 12px;
  color: var(--quick-muted);
  transition: background-color 0.18s ease, color 0.18s ease;
}
.quick-sort-group button[aria-pressed='true'] {
  background: #3d4b37;
  color: #fffef9;
  font-weight: 500;
}
</style>
