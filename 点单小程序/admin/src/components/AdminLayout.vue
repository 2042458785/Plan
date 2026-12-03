<template>
  <div class="atelier">
    <aside class="atelier-sidebar">
      <div class="atelier-brand">
        <router-link to="/orders" class="atelier-logo">
          <span>SUXU</span><small>素序商家后台</small>
        </router-link>
        <div class="mobile-brand-actions">
          <button
            type="button"
            class="sound-toggle"
            :aria-pressed="!muted"
            :title="muted ? '开启新预约提示音' : '静音新预约提示音'"
            @click="toggleMute"
          >
            <i :class="muted ? 'el-icon-turn-off-microphone' : 'el-icon-bell'" aria-hidden="true"></i>
          </button>
          <el-button type="text" class="mobile-signout" @click="signOut">退出登录</el-button>
        </div>
      </div>
      <nav aria-label="商家后台导航">
        <router-link v-for="item in navigation" :key="item.path" :to="item.path">
          <i :class="item.icon" aria-hidden="true"></i>
          <span>{{ item.name }}</span>
          <em
            v-if="item.path === '/orders' && badges.pending > 0"
            class="nav-badge nav-badge-warm"
            :aria-label="'待确认 ' + badges.pending + ' 单'"
            >{{ badges.pending > 99 ? '99+' : badges.pending }}</em
          >
          <em
            v-else-if="item.path === '/products' && badges.lowStock > 0"
            class="nav-badge"
            :aria-label="'低库存 ' + badges.lowStock + ' 件'"
            >{{ badges.lowStock > 99 ? '99+' : badges.lowStock }}</em
          >
        </router-link>
      </nav>
      <div class="sidebar-footer">
        <div class="sidebar-shortcuts">
          <a :href="storefrontURL" target="_blank" rel="noopener" class="sidebar-link">
            <i class="el-icon-link" aria-hidden="true"></i>查看商城
          </a>
          <button
            type="button"
            class="sidebar-link"
            :aria-pressed="!muted"
            @click="toggleMute"
          >
            <i :class="muted ? 'el-icon-close-notification' : 'el-icon-bell'" aria-hidden="true"></i
            >{{ muted ? '提示音已关' : '新单提示音' }}
          </button>
        </div>
        <div class="identity">
          <span aria-hidden="true">S</span><strong>{{ username }}</strong>
        </div>
        <el-button type="text" @click="signOut"
          >退出登录 <i class="el-icon-top-right" aria-hidden="true"></i
        ></el-button>
      </div>
    </aside>
    <div class="atelier-body">
      <main class="atelier-main"><router-view /></main>
    </div>
  </div>
</template>

<script>
import { logout } from '@/api/auth';
import { loadDashboard } from '@/api/catalog';
import { APP_CONFIG } from '@/config';
import { resetSessionVerification } from '@/router';

function playChime() {
  try {
    const AudioCtx = window.AudioContext || window.webkitAudioContext;
    if (!AudioCtx) return;
    const ctx = new AudioCtx();
    const now = ctx.currentTime;
    [660, 880].forEach((freq, i) => {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = 'sine';
      osc.frequency.setValueAtTime(freq, now + i * 0.14);
      gain.gain.setValueAtTime(0.001, now + i * 0.14);
      gain.gain.exponentialRampToValueAtTime(0.12, now + i * 0.14 + 0.02);
      gain.gain.exponentialRampToValueAtTime(0.001, now + i * 0.14 + 0.24);
      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start(now + i * 0.14);
      osc.stop(now + i * 0.14 + 0.26);
    });
    setTimeout(() => ctx.close().catch(() => {}), 700);
  } catch {
    // 浏览器未交互或不支持 Web Audio 时静默跳过
  }
}

export default {
  data: () => ({
    storefrontURL: APP_CONFIG.storefrontURL,
    muted: localStorage.getItem('suxu-admin-muted') === '1',
    badges: { pending: 0, lowStock: 0 },
    knownPending: null,
    pollTimer: null,
    polling: false,
    navigation: [
      { path: '/orders', name: '预约工作台', icon: 'el-icon-s-order' },
      { path: '/products', name: '商品与库存', icon: 'el-icon-goods' },
      { path: '/overview', name: '营业概览', icon: 'el-icon-data-analysis' },
      { path: '/settings', name: '店铺设置', icon: 'el-icon-setting' }
    ]
  }),
  computed: {
    username() {
      return (this.$store.state.UBD.user && this.$store.state.UBD.user.username) || '主理人';
    }
  },
  watch: {
    '$route.meta.title': 'syncTitle'
  },
  mounted() {
    this.pollSummary();
    this.pollTimer = setInterval(this.pollSummary, 10000);
    document.addEventListener('visibilitychange', this.onVisible);
  },
  beforeDestroy() {
    clearInterval(this.pollTimer);
    document.removeEventListener('visibilitychange', this.onVisible);
  },
  methods: {
    syncTitle() {
      const base = `素序 · ${(this.$route.meta && this.$route.meta.title) || '商家工作室'}`;
      document.title = this.badges.pending > 0 ? `(${this.badges.pending} 待确认) ${base}` : base;
    },
    toggleMute() {
      this.muted = !this.muted;
      try {
        localStorage.setItem('suxu-admin-muted', this.muted ? '1' : '0');
      } catch {}
      if (!this.muted) playChime();
      this.$message.info(this.muted ? '已关闭新预约提示音' : '已开启新预约提示音');
    },
    onVisible() {
      if (!document.hidden) this.pollSummary();
    },
    async pollSummary() {
      if (this.polling || document.hidden || (typeof navigator !== 'undefined' && navigator.onLine === false))
        return;
      this.polling = true;
      try {
        const data = await loadDashboard(true);
        const pending = Number(data.pending || 0);
        const lowStock = Number(data.lowStock || 0);
        if (this.knownPending !== null && pending > this.knownPending) {
          if (!this.muted) playChime();
          this.$notify({
            title: '收到新预约',
            message: `当前有 ${pending} 笔预约等待确认`,
            type: 'warning',
            duration: 5000
          });
        }
        this.knownPending = pending;
        this.badges = { pending, lowStock };
        this.syncTitle();
      } catch {
        // 静默忽略角标轮询失败
      } finally {
        this.polling = false;
      }
    },
    async signOut() {
      try {
        await this.$confirm('确定要退出商家后台吗？', '退出登录', {
          confirmButtonText: '退出登录',
          cancelButtonText: '取消',
          type: 'warning'
        });
      } catch {
        return;
      }
      try {
        await logout();
      } catch {
        // 离线或会话已过期时仍允许强制退出本地会话
      } finally {
        resetSessionVerification();
        this.$store.commit('UBD/clearAuthSession');
        this.$router.replace('/login').catch(() => {});
      }
    }
  }
};
</script>
