<template>
  <div class="merchant-login">
    <section class="login-editorial">
      <div class="login-wordmark">SUXU</div>
      <img :src="heroImage" alt="素序布包与首饰系列" />
    </section>
    <section class="login-side">
      <el-form class="merchant-login-form" @submit.native.prevent="submit"
        ><h2>商家登录</h2>
        <div v-if="expired" class="login-notice" role="status">登录已过期，请重新登录</div>
        <el-form-item label="商家账号"
          ><el-input
            aria-label="商家账号"
            v-model.trim="form.username"
            autocomplete="username"
            maxlength="60"
            placeholder="请输入商家账号"
          ></el-input></el-form-item
        ><el-form-item label="登录密码"
          ><el-input
            aria-label="登录密码"
            v-model="form.password"
            type="password"
            autocomplete="current-password"
            show-password
            maxlength="72"
            placeholder="请输入密码"
          ></el-input></el-form-item
        ><el-button native-type="submit" type="primary" :loading="busy" class="full"
          >登录工作室 <i class="el-icon-right"></i></el-button
        ><small>独立管理端 · 仅限授权商家访问</small></el-form
      >
    </section>
  </div>
</template>
<script>
import { login } from '@/api/auth';
export default {
  data: () => ({
    heroImage: process.env.BASE_URL + 'images/hero.jpg',
    form: { username: '', password: '' },
    busy: false
  }),
  computed: {
    expired() {
      return this.$route.query.expired === '1';
    }
  },
  methods: {
    async submit() {
      if (this.busy) return;
      if (!this.form.username || !this.form.password) {
        this.$message.warning('请输入商家账号和登录密码');
        return;
      }
      this.busy = true;
      try {
        const data = await login(this.form);
        this.$store.commit('UBD/setSession', data);
        this.form.password = '';
        const target = typeof this.$route.query.redirect === 'string' ? this.$route.query.redirect : '';
        const safeTarget = target.startsWith('/') && !target.startsWith('//') && target !== '/login' ? target : '/orders';
        this.$router.replace(safeTarget);
      } catch (e) {
        this.$message.error(e.message);
      } finally {
        this.busy = false;
      }
    }
  }
};
</script>
