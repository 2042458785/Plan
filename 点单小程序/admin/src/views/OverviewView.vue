<template>
  <div>
    <div class="page-heading">
      <div>
        <h1>营业概览</h1>
        <p>查看当日预约、实收、待处理单量与商品排行。</p>
      </div>
      <el-button icon="el-icon-refresh" @click="load" :loading="loading">刷新数据</el-button>
    </div>
    <div v-if="loadError" class="connection-alert" role="alert">
      <span>{{ loadError }}</span>
      <el-button size="mini" plain @click="load">立即重试</el-button>
    </div>
    <div class="metric-grid metric-grid-5">
      <article>
        <span>今日实收</span><strong>¥ {{ money(data.revenue || 0) }}</strong>
        <p>已收款且未取消</p>
      </article>
      <article class="metric-clickable" tabindex="0" role="button" @click="goOrders('all')" @keydown.enter="goOrders('all')">
        <span>今日有效预约</span><strong>{{ data.todayOrders || 0 }}<small>单</small></strong>
      </article>
      <article
        class="metric-warm metric-clickable"
        tabindex="0"
        role="button"
        @click="goOrders('pending')"
        @keydown.enter="goOrders('pending')"
      >
        <span>待确认预约</span><strong>{{ data.pending || 0 }}<small>单</small></strong>
      </article>
      <article
        class="metric-clickable"
        tabindex="0"
        role="button"
        @click="goOrders('confirmed')"
        @keydown.enter="goOrders('confirmed')"
      >
        <span>正在备货</span><strong>{{ data.confirmed || 0 }}<small>单</small></strong>
      </article>
      <article
        class="metric-clickable"
        :class="{ 'metric-warm': (data.ready || 0) > 0 }"
        tabindex="0"
        role="button"
        @click="goOrders('ready')"
        @keydown.enter="goOrders('ready')"
      >
        <span>待自提 / 配送</span><strong>{{ data.ready || 0 }}<small>单</small></strong>
      </article>
    </div>
    <div v-if="(data.lowStock || 0) > 0" class="low-stock-banner">
      <span><i class="el-icon-warning-outline"></i> 当前有 <strong>{{ data.lowStock }}</strong> 件在售商品存在低库存或售罄规格</span>
      <el-button size="mini" plain @click="$router.push('/products?filter=low')">前往补货</el-button>
    </div>
    <section class="atelier-panel overview-panel">
      <div class="panel-toolbar">
        <div>
          <h2>今日商品热度</h2>
          <p>按今天未取消订单的实际件数统计</p>
        </div>
        <el-switch v-model="showZero" active-text="含 0 销量" inactive-text="仅已售出" />
      </div>
      <div v-loading="loading" class="ranking">
        <template v-if="rankedItems.length">
          <article v-for="(p, i) in rankedItems" :key="p.id">
            <span class="ranking-index">{{ String(i + 1).padStart(2, '0') }}</span
            ><img :src="p.image" :alt="p.name" loading="lazy" /><strong>{{ p.name }}</strong
            ><el-progress :percentage="Math.floor((p.sold / maxSold) * 100)" :show-text="false" color="#8c7a57"></el-progress
            ><span>{{ p.sold }} 件</span>
          </article>
        </template>
        <div v-else-if="!loading" class="panel-empty">
          <i class="el-icon-data-line"></i>
          <h3>{{ (data.ranking || []).length ? '今日暂未产生售出记录' : '暂无商品数据' }}</h3>
        </div>
      </div>
    </section>
  </div>
</template>
<script>
import { loadDashboard } from '@/api/catalog';
import { money } from '@/utils/money';
export default {
  data: () => ({ data: {}, loading: true, loadError: '', showZero: false }),
  computed: {
    rankedItems() {
      const list = this.data.ranking || [];
      return this.showZero ? list : list.filter(item => item.sold > 0);
    },
    maxSold() {
      return Math.max(1, ...this.rankedItems.map(r => r.sold || 0));
    }
  },
  mounted() {
    this.load();
  },
  methods: {
    money,
    goOrders(status) {
      this.$router.push({ path: '/orders', query: { status } });
    },
    async load() {
      this.loading = true;
      this.loadError = '';
      try {
        this.data = await loadDashboard();
      } catch (e) {
        this.loadError = e.message || '数据加载失败，请重试';
      } finally {
        this.loading = false;
      }
    }
  }
};
</script>
