<template>
  <div>
    <div class="page-heading">
      <div>
        <h1>预约工作台</h1>
        <p>查看预约、收款和配送地址，点击统计卡片可快速筛选。</p>
      </div>
      <div class="heading-actions">
        <el-button icon="el-icon-refresh" :loading="loading" @click="load(true)">刷新</el-button>
        <ShopQR />
        <el-dropdown trigger="click" @command="exportCSV">
          <el-button icon="el-icon-download" :loading="exporting">
            导出订单 <i class="el-icon-arrow-down el-icon--right"></i>
          </el-button>
          <el-dropdown-menu slot="dropdown">
            <el-dropdown-item command="filtered">导出当前筛选</el-dropdown-item>
            <el-dropdown-item command="all">导出全部订单</el-dropdown-item>
          </el-dropdown-menu>
        </el-dropdown>
      </div>
    </div>
    <div class="metric-grid metric-grid-5">
      <article>
        <span>今日实收</span><strong>¥ {{ money(metrics.revenue || 0) }}</strong>
        <p>已收款且未取消的今日订单</p>
      </article>
      <article class="metric-clickable" tabindex="0" role="button" @click="selectStatus('all')" @keydown.enter="selectStatus('all')">
        <span>今日有效预约</span><strong>{{ metrics.todayOrders || 0 }}<small>单</small></strong>
      </article>
      <article
        class="metric-warm metric-clickable"
        :class="{ 'metric-active': status === 'pending' }"
        tabindex="0"
        role="button"
        @click="selectStatus('pending')"
        @keydown.enter="selectStatus('pending')"
      >
        <span>等待确认</span><strong>{{ metrics.pending || 0 }}<small>单</small></strong>
      </article>
      <article
        class="metric-clickable"
        :class="{ 'metric-active': status === 'confirmed' }"
        tabindex="0"
        role="button"
        @click="selectStatus('confirmed')"
        @keydown.enter="selectStatus('confirmed')"
      >
        <span>正在备货</span><strong>{{ metrics.confirmed || 0 }}<small>单</small></strong>
      </article>
      <article
        class="metric-clickable"
        :class="{ 'metric-active': status === 'ready', 'metric-warm': (metrics.ready || 0) > 0 }"
        tabindex="0"
        role="button"
        @click="selectStatus('ready')"
        @keydown.enter="selectStatus('ready')"
      >
        <span>待自提 / 配送</span><strong>{{ metrics.ready || 0 }}<small>单</small></strong>
      </article>
    </div>
    <div v-if="connectionError" class="connection-alert" role="alert">
      <span>{{ connectionError }}</span>
      <el-button size="mini" plain @click="load(true)">立即重试</el-button>
    </div>
    <section class="atelier-panel">
      <div class="panel-toolbar order-toolbar">
        <el-radio-group aria-label="筛选预约状态" v-model="status" size="small" @change="changeFilter"
          ><el-radio-button v-for="item in filters" :key="item.value" :label="item.value"
            >{{ item.label
            }}<template v-if="filterCount(item.value) > 0"> ({{ filterCount(item.value) }})</template></el-radio-button
          ></el-radio-group
        ><el-input
          v-model="query"
          prefix-icon="el-icon-search"
          aria-label="搜索预约"
          placeholder="搜索预约号、顾客、联系方式、地址或商品"
          clearable
          @input="queueSearch"
        ></el-input>
      </div>
      <div class="list-summary">
        <span>{{ total }} 笔预约 <small>按最新下单排序</small></span
        ><span><i class="live-dot" :class="{ paused: !!connectionError }"></i>{{ connectionError ? '重试中' : '自动刷新' }}</span>
      </div>
      <div v-if="!orders.length && !loading" class="panel-empty">
        <i class="el-icon-document-copy"></i>
        <h3>{{ query ? '没有匹配的预约' : '当前没有预约' }}</h3>
      </div>
      <div v-loading="loading" class="order-grid">
        <article v-for="o in orders" :key="o.id" class="reservation-card">
          <header>
            <div>
              <span>预约编号</span>
              <h2 class="order-number-row">
                <span>{{ o.number }}</span>
                <button
                  type="button"
                  class="inline-copy-btn"
                  title="复制预约编号"
                  :aria-label="'复制预约编号 ' + o.number"
                  @click="copyText(o.number, '预约编号')"
                >
                  <i class="el-icon-copy-document"></i>
                </button>
              </h2>
            </div>
            <el-tag size="small" :type="tagType(o.status)" effect="plain">{{ orderStatus(o) }}</el-tag>
          </header>
          <div class="reservation-meta">
            <span
              >{{ o.customer || '到店顾客'
              }}<small v-if="o.customerNumber"> · {{ o.customerNumber }}</small></span
            ><span>{{ time(o.createdAt) }}</span>
          </div>
          <div class="reservation-items">
            <div v-for="(item, index) in o.items" :key="index">
              <span
                >{{ item.name }} <b>×{{ item.quantity }}</b
                ><small>{{ item.variant }} · {{ item.color }}</small></span
              ><strong>¥ {{ money(item.price * item.quantity) }}</strong>
            </div>
          </div>
          <div class="reservation-note">
            <strong>{{ o.fulfillment === 'delivery' ? '送货上门' : '自提' }}</strong>
            <div v-if="o.contact" class="copyable-line">
              <span>
                联系方式：<a v-if="isPhone(o.contact)" :href="'tel:' + o.contact" class="contact-tel">{{
                  o.contact
                }}</a
                ><template v-else>{{ o.contact }}</template>
              </span>
              <button
                type="button"
                class="inline-copy-btn"
                title="复制联系方式"
                @click="copyText(o.contact, '联系方式')"
              >
                复制
              </button>
            </div>
            <div v-if="o.fulfillment === 'delivery'">
              <div class="copyable-line">
                <span>配送地址：{{ o.address }}</span>
                <button
                  v-if="o.address"
                  type="button"
                  class="inline-copy-btn"
                  title="复制配送地址"
                  @click="copyText(o.address, '配送地址')"
                >
                  复制
                </button>
              </div>
              <div>配送费：¥ {{ money(o.deliveryFee) }}</div>
            </div>
            <div v-else>{{ o.pickup || '营业时间内自提' }}</div>
          </div>
          <div v-if="o.note" class="reservation-note">留言：{{ o.note }}</div>
          <div class="reservation-amount">
            <span
              >合计 <strong>¥ {{ money(o.total) }}</strong></span
            ><el-button
              size="mini"
              :type="o.paid ? 'success' : ''"
              plain
              :loading="isWorking(o.id)"
              :disabled="isWorking(o.id)"
              @click="togglePaid(o)"
              >{{ o.paid ? '已收款' : '标记收款' }}</el-button
            >
          </div>
          <div class="reservation-actions">
            <el-button
              v-if="next[o.status]"
              size="small"
              type="primary"
              :loading="isWorking(o.id)"
              :disabled="isWorking(o.id)"
              @click="advance(o)"
              >{{ o.status === 'ready' && o.fulfillment === 'delivery' ? '确认已送达' : actions[o.status] }}
              <i class="el-icon-right"></i></el-button
            ><el-button
              v-if="['pending', 'confirmed', 'ready'].includes(o.status)"
              size="small"
              type="text"
              :disabled="isWorking(o.id)"
              @click="cancel(o)"
              >取消预约</el-button
            ><span v-if="!next[o.status]">{{ orderStatus(o) }}</span>
          </div>
        </article>
      </div>
      <div class="pagination-row">
        <el-pagination
          background
          layout="prev,pager,next,total"
          :current-page="page"
          :page-size="size"
          :total="total"
          @current-change="changePage"
        ></el-pagination>
      </div>
    </section>
  </div>
</template>
<script>
import ShopQR from '@/components/ShopQR.vue';
import { loadOrders, updateOrder, STATUS } from '@/api/orders';
import { loadDashboard } from '@/api/catalog';
import { money } from '@/utils/money';

const VALID_STATUSES = ['active', 'pending', 'confirmed', 'ready', 'completed', 'cancelled', 'all'];

export default {
  components: { ShopQR },
  data: () => ({
    orders: [],
    metrics: {},
    total: 0,
    page: 1,
    size: 30,
    status: 'active',
    query: '',
    loading: true,
    exporting: false,
    workingIds: {},
    connectionError: '',
    pollTimer: null,
    pollDelay: 4000,
    searchTimer: null,
    loadSequence: 0,
    activeLoads: 0,
    metricsPending: false,
    destroyed: false,
    next: { pending: 'confirmed', confirmed: 'ready', ready: 'completed' },
    actions: { pending: '确认并备货', confirmed: '备货完成', ready: '确认已自提' },
    filters: [
      { value: 'active', label: '进行中' },
      { value: 'pending', label: '待确认' },
      { value: 'confirmed', label: '备货中' },
      { value: 'ready', label: '待自提 / 配送' },
      { value: 'completed', label: '已完成' },
      { value: 'cancelled', label: '已取消' },
      { value: 'all', label: '全部' }
    ]
  }),
  watch: {
    '$route.query.status'(val) {
      if (val && VALID_STATUSES.includes(val) && val !== this.status) {
        this.status = val;
        this.changeFilter();
      }
    }
  },
  mounted() {
    const initialStatus = this.$route.query && this.$route.query.status;
    if (initialStatus && VALID_STATUSES.includes(initialStatus)) this.status = initialStatus;
    this.load(true).finally(() => this.schedulePoll());
    document.addEventListener('visibilitychange', this.onVisible);
  },
  beforeDestroy() {
    this.destroyed = true;
    clearTimeout(this.pollTimer);
    clearTimeout(this.searchTimer);
    document.removeEventListener('visibilitychange', this.onVisible);
    this.loadSequence++;
  },
  methods: {
    money,
    isWorking(id) {
      return Boolean(this.workingIds[id]);
    },
    isPhone(value) {
      return /^(\+86\s*)?1[3-9]\d{9}$/.test(String(value || '').trim());
    },
    filterCount(value) {
      if (value === 'pending') return Number(this.metrics.pending || 0);
      if (value === 'confirmed') return Number(this.metrics.confirmed || 0);
      if (value === 'ready') return Number(this.metrics.ready || 0);
      return 0;
    },
    selectStatus(value) {
      if (this.status === value) return;
      this.status = value;
      this.changeFilter();
    },
    orderStatus(o) {
      return o.status === 'ready' && o.fulfillment === 'delivery' ? '待配送' : STATUS[o.status] || o.status;
    },
    time(d) {
      const date = new Date(d);
      if (Number.isNaN(date.getTime())) return '—';
      return date.toLocaleString('zh-CN', {
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit'
      });
    },
    tagType(s) {
      return { pending: 'warning', confirmed: '', ready: 'success', completed: 'info', cancelled: 'info' }[s];
    },
    async copyText(text, label) {
      if (!text) return;
      try {
        if (navigator.clipboard && navigator.clipboard.writeText) {
          await navigator.clipboard.writeText(text);
        } else {
          const area = document.createElement('textarea');
          area.value = text;
          area.style.position = 'fixed';
          area.style.opacity = '0';
          document.body.appendChild(area);
          area.select();
          document.execCommand('copy');
          document.body.removeChild(area);
        }
        this.$message.success(`${label}已复制`);
      } catch {
        this.$message.warning('复制失败，请长按手动选择');
      }
    },
    schedulePoll() {
      clearTimeout(this.pollTimer);
      if (this.destroyed) return;
      this.pollTimer = setTimeout(async () => {
        if (
          !this.destroyed &&
          !document.hidden &&
          (typeof navigator === 'undefined' || navigator.onLine !== false) &&
          this.activeLoads === 0 &&
          Object.keys(this.workingIds).length === 0 &&
          !this.searchTimer
        ) {
          await this.load(false);
        }
        this.schedulePoll();
      }, this.pollDelay);
    },
    onVisible() {
      if (!document.hidden && this.activeLoads === 0 && !this.searchTimer) {
        this.pollDelay = 4000;
        void this.load(false);
      }
    },
    async refreshMetrics() {
      if (this.metricsPending) return;
      this.metricsPending = true;
      try {
        this.metrics = await loadDashboard(true);
      } catch {
        // 列表独立更新，统计请求失败时保留上一次结果。
      } finally {
        this.metricsPending = false;
      }
    },
    async load(show = true) {
      const sequence = ++this.loadSequence;
      if (show) this.loading = true;
      this.activeLoads++;
      void this.refreshMetrics();
      try {
        const data = await loadOrders({
          page: this.page,
          size: this.size,
          status: this.status,
          search: this.query.trim()
        });
        if (sequence !== this.loadSequence) return;
        const lastPage = Math.max(1, Math.ceil(data.total / this.size));
        if (this.page > lastPage) {
          this.page = lastPage;
          await this.load(show);
          return;
        }
        this.orders = data.items || [];
        this.total = data.total;
        this.connectionError = '';
        this.pollDelay = 4000;
      } catch (error) {
        if (sequence === this.loadSequence) {
          this.connectionError = error.message;
          this.pollDelay = Math.min(30000, this.pollDelay * 2);
        }
      } finally {
        this.activeLoads = Math.max(0, this.activeLoads - 1);
        if (sequence === this.loadSequence) {
          this.loading = false;
        }
      }
    },
    changeFilter() {
      clearTimeout(this.searchTimer);
      this.searchTimer = null;
      this.page = 1;
      this.load();
    },
    queueSearch() {
      clearTimeout(this.searchTimer);
      this.loadSequence++;
      this.searchTimer = setTimeout(this.changeFilter, 300);
    },
    changePage(page) {
      this.page = page;
      this.load();
    },
    async patch(o, body) {
      if (this.isWorking(o.id)) return;
      this.$set(this.workingIds, o.id, true);
      try {
        const latest = this.orders.find(item => item.id === o.id) || o;
        await updateOrder(latest.id, { ...body, version: latest.version });
        await this.load(false);
        this.$message.success('预约已更新');
      } catch (e) {
        this.$message.error(e.message);
        await this.load(false);
      } finally {
        this.$delete(this.workingIds, o.id);
      }
    },
    async togglePaid(o) {
      if (o.paid) {
        try {
          await this.$confirm('确定将此订单改为“未收款”吗？当日实收金额会相应扣减。', '撤销收款标记', {
            confirmButtonText: '确认改为未收款',
            cancelButtonText: '取消',
            type: 'warning'
          });
        } catch {
          return;
        }
      }
      await this.patch(o, { paid: !o.paid });
    },
    async advance(o) {
      const target = this.next[o.status];
      if (!target) return;
      if (target === 'completed' && !o.paid) {
        try {
          await this.$confirm(
            `该预约尚未标记收款（合计 ¥ ${money(o.total)}），是否同时标记为已收款并完成？`,
            '尚未标记收款',
            {
              distinguishCancelAndClose: true,
              confirmButtonText: '已收款并完成',
              cancelButtonText: '仅完成（未收款）',
              type: 'warning'
            }
          );
          await this.patch(o, { status: 'completed', paid: true });
        } catch (action) {
          if (action === 'cancel') {
            await this.patch(o, { status: 'completed' });
          }
        }
        return;
      }
      await this.patch(o, { status: target });
    },
    async cancel(o) {
      const id = o.id;
      try {
        await this.$confirm(
          '取消后返还仍在目录中的商品库存。若已收款，请先与顾客确认线下退款安排。',
          '取消预约',
          { confirmButtonText: '确认取消', cancelButtonText: '保留预约', type: 'warning' }
        );
        const latest = this.orders.find(item => item.id === id) || o;
        await this.patch(latest, { status: 'cancelled' });
      } catch {}
    },
    async exportCSV(scope = 'all') {
      this.exporting = true;
      try {
        const seen = new Map();
        let page = 1;
        let total = 1;
        const params =
          scope === 'filtered'
            ? { status: this.status, search: this.query.trim() }
            : { status: 'all', search: '' };
        while (seen.size < total) {
          const data = await loadOrders({ page, size: 200, ...params });
          total = data.total;
          const items = data.items || [];
          if (!items.length) break;
          for (const item of items) seen.set(item.id, item);
          if (items.length < 200) break;
          page++;
        }
        const rows = Array.from(seen.values());
        if (!rows.length) {
          this.$message.info('暂无可导出的预约订单');
          return;
        }
        const formatDateTime = d => {
          const dt = new Date(d);
          return Number.isNaN(dt.getTime()) ? '' : dt.toLocaleString('zh-CN', { hour12: false });
        };
        const data = [
          [
            '预约号',
            '下单时间',
            '顾客',
            '顾客编号',
            '联系方式',
            '取货方式',
            '地址 / 自提安排',
            '商品与规格',
            '顾客留言',
            '配送费（元）',
            '金额（元）',
            '状态',
            '收款'
          ],
          ...rows.map(o => [
            o.number,
            formatDateTime(o.createdAt),
            o.customer,
            o.customerNumber,
            o.contact,
            o.fulfillment === 'delivery' ? '送货上门' : '自提',
            o.address || o.pickup,
            (o.items || []).map(i => `${i.name} ${i.variant} ${i.color} ×${i.quantity}`).join(' / '),
            o.note || '',
            money(o.deliveryFee || 0),
            money(o.total),
            this.orderStatus(o),
            o.paid ? '已收款' : '未收款'
          ])
        ];
        const escape = v =>
          '"' +
          String(v == null ? '' : v)
            .replace(/^[=+@\-\t\r]/, "'$&")
            .replace(/"/g, '""') +
          '"';
        const url = URL.createObjectURL(
          new Blob(['\ufeff' + data.map(r => r.map(escape).join(',')).join('\r\n')], {
            type: 'text/csv;charset=utf-8;'
          })
        );
        const a = document.createElement('a');
        a.href = url;
        a.download = `素序预约订单-${new Date().toISOString().slice(0, 10)}.csv`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        setTimeout(() => URL.revokeObjectURL(url), 1000);
        this.$message.success(`已导出 ${rows.length} 笔订单`);
      } catch (e) {
        this.$message.error(e.message);
      } finally {
        this.exporting = false;
      }
    }
  }
};
</script>
