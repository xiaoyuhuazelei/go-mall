<script setup lang="ts">
/**
 * 登录/注册共用的独立认证外壳。
 * 左侧是品牌故事面板（窄屏隐藏），右侧通过默认插槽放表单、footer 插槽放辅助链接。
 */
import AppIcon from '@/components/AppIcon.vue'
import BrandMark from '@/components/BrandMark.vue'

defineProps<{
  eyebrow: string
  title: string
  description: string
}>()
</script>

<template>
  <div class="auth-page">
    <div class="auth-page__inner">
      <header class="auth-top">
        <BrandMark />
        <RouterLink to="/" class="auth-top__link">
          <AppIcon name="home" :size="15" />
          回到商城
        </RouterLink>
      </header>

      <div class="auth-layout">
        <!-- 品牌故事面板是纯装饰，aria-hidden 避免读屏器重复朗读 -->
        <section class="auth-story" aria-hidden="true">
          <div class="auth-story__ring auth-story__ring--one"></div>
          <div class="auth-story__ring auth-story__ring--two"></div>

          <div class="auth-story__content">
            <span class="eyebrow auth-story__eyebrow">MALL 选物</span>
            <h2>把喜欢的，<br /><em>慢慢放进日常。</em></h2>
            <p>认真挑选每一件上架的好物，也认真对待每一次下单。</p>
          </div>

          <div class="auth-story__shelf">
            <div class="auth-card auth-card--one">
              <span>01</span>
              <strong>Weekly picks</strong>
              <small>本周精选</small>
            </div>
            <div class="auth-card auth-card--two">
              <span>02</span>
              <strong>Slow living</strong>
              <small>慢一点，也没关系</small>
            </div>
            <div class="auth-card auth-card--three">
              <span>03</span>
              <strong>Just arrived</strong>
              <small>新到好物</small>
            </div>
          </div>

          <blockquote class="auth-story__quote">
            “买东西不一定要赶时间，<br />想想它会不会真的走进你的日常。”
          </blockquote>
        </section>

        <!-- 表单面板：标题由页面传入，默认插槽放表单，footer 插槽放注册/登录互跳 -->
        <section class="auth-panel">
          <div class="auth-panel__head">
            <span class="eyebrow">{{ eyebrow }}</span>
            <h1>{{ title }}</h1>
            <p>{{ description }}</p>
          </div>

          <slot />

          <div class="auth-panel__footer">
            <slot name="footer" />
          </div>
        </section>
      </div>
    </div>
  </div>
</template>

<style scoped>
.auth-page {
  position: relative;
  min-height: 100vh;
  overflow: hidden;
  background:
    radial-gradient(circle at 4% 10%, rgba(227, 161, 43, 0.16), transparent 24rem),
    radial-gradient(circle at 96% 88%, rgba(217, 72, 15, 0.1), transparent 26rem),
    var(--cream);
}

.auth-page::before {
  content: '';
  position: absolute;
  inset: 0;
  pointer-events: none;
  background-image:
    linear-gradient(rgba(32, 28, 24, 0.028) 1px, transparent 1px),
    linear-gradient(90deg, rgba(32, 28, 24, 0.028) 1px, transparent 1px);
  background-size: 4.5rem 4.5rem;
  mask-image: linear-gradient(to bottom, black, transparent 65%);
}

.auth-page__inner {
  position: relative;
  z-index: 1;
  width: min(1200px, calc(100% - 3rem));
  margin-inline: auto;
  padding: 1.4rem 0 2.2rem;
}

.auth-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
}

.auth-top__link {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.55rem 0.85rem;
  border: 1px solid var(--line);
  border-radius: 999px;
  color: var(--ink-2);
  background: rgba(255, 253, 248, 0.55);
  font-size: 0.76rem;
  transition:
    color 0.2s ease,
    background 0.2s ease,
    border-color 0.2s ease;
}

.auth-top__link:hover {
  color: var(--accent);
  border-color: rgba(217, 72, 15, 0.26);
  background: rgba(255, 253, 248, 0.88);
}

.auth-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.08fr) minmax(23rem, 0.92fr);
  align-items: stretch;
  gap: 1.5rem;
  margin-top: 2.2rem;
}

.auth-story {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  min-height: 37rem;
  padding: 3rem;
  overflow: hidden;
  border-radius: 2.4rem;
  color: var(--paper);
  background:
    radial-gradient(circle at 95% 6%, rgba(227, 161, 43, 0.28), transparent 17rem),
    linear-gradient(145deg, #2a2520, #1a1612);
  box-shadow: 0 24px 60px rgba(32, 28, 24, 0.18);
  isolation: isolate;
}

.auth-story__ring {
  position: absolute;
  z-index: -1;
  border: 1px solid rgba(255, 248, 236, 0.12);
  border-radius: 50%;
  pointer-events: none;
}

.auth-story__ring--one {
  top: -8rem;
  right: -6rem;
  width: 23rem;
  height: 23rem;
}

.auth-story__ring--two {
  right: -3rem;
  bottom: -7rem;
  width: 17rem;
  height: 17rem;
}

.auth-story__content {
  position: relative;
  z-index: 2;
  max-width: 29rem;
}

.auth-story__eyebrow {
  color: var(--amber);
}

.auth-story h2 {
  margin-top: 1rem;
  font-family: var(--font-display);
  font-size: clamp(2.4rem, 4.4vw, 3.7rem);
  font-weight: 600;
  line-height: 1.18;
  letter-spacing: -0.025em;
}

.auth-story h2 em {
  color: var(--amber);
  font-style: normal;
}

.auth-story__content p {
  max-width: 24rem;
  margin-top: 1.1rem;
  color: rgba(255, 248, 236, 0.58);
  font-size: 0.88rem;
  line-height: 1.9;
}

.auth-story__shelf {
  position: relative;
  align-self: flex-end;
  width: 16rem;
  height: 12.3rem;
  margin-top: 2rem;
}

.auth-card {
  position: absolute;
  display: flex;
  flex-direction: column;
  padding: 0.85rem;
  border: 1px solid rgba(255, 253, 248, 0.4);
  border-radius: 1.15rem;
  color: var(--ink);
  box-shadow: 0 14px 30px rgba(0, 0, 0, 0.22);
  transform: rotate(4deg);
}

.auth-card span {
  font-size: 0.58rem;
  letter-spacing: 0.12em;
  opacity: 0.55;
}

.auth-card strong {
  margin-top: 1.2rem;
  font-family: var(--font-display);
  font-size: 0.92rem;
  font-weight: 600;
}

.auth-card small {
  margin-top: 0.22rem;
  font-size: 0.64rem;
  opacity: 0.65;
}

.auth-card--one {
  top: 0;
  right: 0.7rem;
  width: 9.6rem;
  height: 7.4rem;
  background: linear-gradient(145deg, #f9e5d6, #efb78f);
}

.auth-card--two {
  top: 2.4rem;
  left: 0;
  width: 9rem;
  height: 7rem;
  background: linear-gradient(145deg, #e0ebdd, #aac4a5);
  transform: rotate(-6deg);
}

.auth-card--three {
  right: 0;
  bottom: 0;
  width: 8.4rem;
  height: 6.5rem;
  background: linear-gradient(145deg, #f7ecc6, #e8c778);
  transform: rotate(-2.5deg);
}

.auth-story__quote {
  position: relative;
  z-index: 2;
  margin: 2.2rem 0 0;
  padding-top: 1.1rem;
  border-top: 1px solid rgba(255, 248, 236, 0.14);
  color: rgba(255, 248, 236, 0.58);
  font-family: var(--font-display);
  font-size: 0.9rem;
  line-height: 1.8;
}

.auth-panel {
  align-self: center;
  padding: 2.4rem;
  border: 1px solid rgba(255, 253, 248, 0.7);
  border-radius: 2.4rem;
  background: rgba(255, 253, 248, 0.78);
  box-shadow: 0 24px 60px rgba(89, 58, 25, 0.1);
  backdrop-filter: blur(14px);
}

.auth-panel__head h1 {
  margin-top: 0.55rem;
  font-family: var(--font-display);
  font-size: clamp(2rem, 3vw, 2.7rem);
  font-weight: 600;
  line-height: 1.2;
  letter-spacing: -0.02em;
}

.auth-panel__head p {
  margin-top: 0.65rem;
  color: var(--ink-2);
  font-size: 0.82rem;
  line-height: 1.75;
}

.auth-panel__footer {
  margin-top: 1.5rem;
  padding-top: 1.2rem;
  border-top: 1px solid var(--line);
  color: var(--ink-2);
  font-size: 0.78rem;
  line-height: 1.7;
  text-align: center;
}

@media (max-width: 960px) {
  .auth-layout {
    grid-template-columns: 1fr;
    max-width: 34rem;
    margin-inline: auto;
  }

  .auth-story {
    display: none;
  }

  .auth-panel {
    align-self: start;
  }
}

@media (max-width: 640px) {
  .auth-page__inner {
    width: min(1200px, calc(100% - 1.6rem));
    padding-top: 1rem;
  }

  .auth-panel {
    padding: 1.5rem;
    border-radius: 1.8rem;
  }

  .auth-top__link {
    font-size: 0.7rem;
  }
}
</style>
