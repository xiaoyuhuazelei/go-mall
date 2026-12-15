<script setup lang="ts">
/**
 * 404 页面：保留商城视觉，给出回首页和继续逛商品的出口。
 */
import AppIcon from '@/components/AppIcon.vue'
</script>

<template>
  <div class="not-found-page page">
    <div class="container">
      <div class="not-found">
        <div class="not-found__art" aria-hidden="true">
          <span class="not-found__code">404</span>
          <span class="not-found__orb not-found__orb--one"></span>
          <span class="not-found__orb not-found__orb--two"></span>
        </div>
        <div class="not-found__copy">
          <span class="eyebrow"><AppIcon name="sparkle" :size="13" /> Lost in the shelf</span>
          <h1>这一页，<br />好像不在货架上。</h1>
          <p>可能是链接写错了，也可能这里的东西已经暂时收起来了。没关系，回到首页，或者继续逛逛。</p>
          <div class="not-found__actions">
            <RouterLink :to="{ name: 'home' }" class="btn btn--primary btn--lg">
              <AppIcon name="home" :size="17" />
              回到首页
            </RouterLink>
            <RouterLink :to="{ name: 'products' }" class="btn btn--ghost btn--lg">
              全部商品
              <AppIcon name="arrow-right" :size="17" />
            </RouterLink>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.not-found-page {
  display: grid;
  place-items: center;
  min-height: 62vh;
}

.not-found {
  display: grid;
  grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.1fr);
  align-items: center;
  gap: 3rem;
}

.not-found__art {
  position: relative;
  display: grid;
  place-items: center;
  min-height: 22rem;
  overflow: hidden;
  border-radius: 2.2rem;
  background:
    radial-gradient(circle at 75% 20%, rgba(227, 161, 43, 0.32), transparent 12rem),
    linear-gradient(145deg, #f9e4d4, #eeb68e);
}

.not-found__code {
  position: relative;
  z-index: 2;
  color: rgba(122, 50, 23, 0.72);
  font-family: var(--font-display);
  font-size: clamp(6rem, 12vw, 10rem);
  font-weight: 600;
  line-height: 0.85;
  letter-spacing: -0.06em;
}

.not-found__orb {
  position: absolute;
  border: 1px solid rgba(122, 50, 23, 0.2);
  border-radius: 50%;
}

.not-found__orb--one {
  top: -4rem;
  right: -3rem;
  width: 13rem;
  height: 13rem;
}

.not-found__orb--two {
  bottom: -4rem;
  left: -3rem;
  width: 10rem;
  height: 10rem;
}

.not-found__copy h1 {
  margin-top: 1rem;
  font-family: var(--font-display);
  font-size: clamp(2.4rem, 4.8vw, 4rem);
  font-weight: 600;
  line-height: 1.18;
  letter-spacing: -0.025em;
}

.not-found__copy p {
  max-width: 30rem;
  margin-top: 1rem;
  color: var(--ink-2);
  font-size: 0.9rem;
  line-height: 1.9;
}

.not-found__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.75rem;
  margin-top: 1.8rem;
}

@media (max-width: 860px) {
  .not-found {
    grid-template-columns: 1fr;
    gap: 2rem;
  }

  .not-found__art {
    min-height: 16rem;
  }
}

@media (max-width: 640px) {
  .not-found__actions {
    align-items: stretch;
    flex-direction: column;
  }

  .not-found__actions .btn {
    width: 100%;
  }
}
</style>
