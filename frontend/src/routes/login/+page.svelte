<script lang="ts">
  import { signInWithPopup, GoogleAuthProvider } from "firebase/auth";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { auth } from "$lib/firebase";
  import { api } from "$lib/api";
  import { snackbarStore } from "$lib/stores/snackbar";
  import ThemeToggle from "$lib/components/ThemeToggle.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import { URL_CODIGO_FONTE } from "$lib/codigoFonte";

  let loading = $state(false);

  async function signIn(): Promise<void> {
    loading = true;
    try {
      const provider = new GoogleAuthProvider();
      await signInWithPopup(auth, provider);
      await api.syncUser();
      const redirect = $page.url.searchParams.get("redirect") ?? "/";
      await goto(redirect);
    } catch (e) {
      snackbarStore.show({
        text: "Falha ao autenticar. Tente novamente.",
        severity: "error",
      });
      console.error(e);
    } finally {
      loading = false;
    }
  }
</script>

<div class="theme-toggle-fixed">
  <ThemeToggle />
</div>

<div class="root">
  <!-- ── Painel escuro: identidade + decoração ── -->
  <div class="panel-dark">
    <!--
      Marca-d'água decorativa: videira de Allan Kardec (1862, domínio público).
      Origem: https://extras.ceallankardec.org.br/videira_kardec.png
    -->
    <img
      class="videira"
      src="/videira-kardec.png"
      alt=""
      aria-hidden="true"
      data-decorativo
      width="2457"
      height="987"
      decoding="async"
    />

    <div class="dark-body">
      <!-- logo -->
      <div class="dark-logo">
        <img
          src="/logo-mandala.svg"
          alt=""
          width="48"
          height="48"
          aria-hidden="true"
        />
        <span class="dark-logo-name">e-vinha</span>
      </div>

      <!-- headline -->
      <div class="dark-headline">
        <h1 class="dark-title">Você chegou no lugar certo.</h1>
        <p class="dark-sub">
          Os dados de trabalho das atividades da casa ficam aqui.
        </p>
      </div>
    </div>

    <!-- rodapé do painel -->
    <p class="dark-footer">
      JASSG · Uso interno ·
      <a
        class="codigo-fonte"
        href={URL_CODIGO_FONTE}
        target="_blank"
        rel="noopener noreferrer">Código-fonte</a
      >
    </p>
  </div>

  <!-- ── Painel claro: CTA ── -->
  <div class="panel-light">
    <div class="light-body">
      <div class="light-header">
        <h2 class="light-title">Bem-vindo ao <strong>e-vinha</strong></h2>
        <p class="light-sub">
          Entre com sua conta Google autorizada pelo JASSG para acessar o
          sistema.
        </p>
      </div>

      <button
        class="google-btn"
        type="button"
        disabled={loading}
        onclick={signIn}
        aria-busy={loading}
      >
        {#if loading}
          <LoadingFeedback variant="spinner" size={20} />
          <span>Entrando…</span>
        {:else}
          <svg class="g-logo" viewBox="0 0 48 48" aria-hidden="true">
            <path
              fill="#EA4335"
              d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z"
            />
            <path
              fill="#4285F4"
              d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z"
            />
            <path
              fill="#FBBC05"
              d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z"
            />
            <path
              fill="#34A853"
              d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z"
            />
          </svg>
          <span>Entrar com Google</span>
        {/if}
      </button>

      <p class="light-hint">Apenas contas autorizadas têm acesso.</p>
    </div>
  </div>
</div>

<style>
  .theme-toggle-fixed {
    position: fixed;
    top: calc(1rem + var(--ambiente-faixa-altura, 0px));
    right: 1rem;
    z-index: 10;
  }

  /* mobile: sobre o painel escuro — forçar ícone branco */
  .theme-toggle-fixed :global(.theme-toggle) {
    color: white;
  }
  .theme-toggle-fixed :global(.theme-toggle:hover),
  .theme-toggle-fixed :global(.theme-toggle:focus-visible) {
    background: color-mix(in srgb, white 12%, transparent);
  }

  /* desktop: sobre o painel branco — cores normais */
  @media (min-width: 768px) {
    .theme-toggle-fixed :global(.theme-toggle) {
      color: var(--m3c-on-surface);
    }
    .theme-toggle-fixed :global(.theme-toggle:hover),
    .theme-toggle-fixed :global(.theme-toggle:focus-visible) {
      background: var(--m3c-surface-container-high);
    }
  }

  /* ── Root: mobile = coluna, desktop = linha ── */
  .root {
    min-height: calc(100dvh - var(--ambiente-faixa-altura, 0px));
    display: flex;
    flex-direction: column;
  }

  /* ════════════════════════════════
     PAINEL ESCURO
  ════════════════════════════════ */
  .panel-dark {
    position: relative;
    overflow: hidden;
    flex: none; /* mobile: dimensionado pelo conteúdo, não cresce */
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 1.5rem;
    padding: 2.25rem 2rem 1.75rem;
    background: color-mix(in srgb, var(--m3c-primary) 55%, black);
    color: white;
  }

  /*
   * Marca-d'água: traço preto sobre branco, invertido e clareado com screen.
   * opacity <= OPACIDADE_MAX_VIDEIRA (0.06, ambienteContraste.test.ts): acima
   * disso o texto branco cai abaixo de 4.5:1 no tema escuro.
   * A borda inferior fica ACIMA do .dark-footer (bottom = padding-bottom do
   * breakpoint + folga), para não passar sob o rodapé de baixo contraste.
   */
  .videira {
    position: absolute;
    right: -8%;
    bottom: calc(1.75rem + 1.5rem);
    width: 125%;
    max-width: none;
    height: auto;
    pointer-events: none;
    filter: invert(1);
    mix-blend-mode: screen;
    opacity: 0.06;
  }

  .dark-body {
    display: flex;
    flex-direction: column;
    gap: 2rem;
    position: relative; /* sobre a marca-d'água */
  }

  .dark-logo {
    display: flex;
    align-items: center;
    gap: 0.625rem;
  }
  .dark-logo img {
    width: 40px;
    height: 40px;
    border-radius: 50%;
  }
  .dark-logo-name {
    font-size: 1.125rem;
    font-weight: 700;
    letter-spacing: -0.01em;
    color: white;
  }

  .dark-title {
    margin: 0;
    font-size: clamp(1.5rem, 6vw, 2.125rem);
    font-weight: 800;
    line-height: 1.15;
    letter-spacing: -0.02em;
    color: white;
  }

  /* Branco sólido (sem alfa): o contraste calculado no teste só vale assim. */
  .dark-sub {
    margin: 0.75rem 0 0;
    font-size: 1rem;
    font-weight: 400;
    line-height: 1.5;
    color: white;
  }

  .dark-footer {
    margin: 0;
    font-size: 0.6875rem;
    color: color-mix(in srgb, white 40%, transparent);
    letter-spacing: 0.06em;
    text-transform: uppercase;
    position: relative;
  }

  /* Link do código-fonte (AGPL §13): mais claro que o rodapé, para ser achável. */
  .codigo-fonte {
    color: color-mix(in srgb, white 80%, transparent);
    text-decoration: underline;
    text-underline-offset: 2px;
  }
  .codigo-fonte:hover,
  .codigo-fonte:focus-visible {
    color: white;
  }

  /* ════════════════════════════════
     PAINEL CLARO
  ════════════════════════════════ */
  .panel-light {
    flex: 1; /* mobile: cresce para preencher o restante da tela */
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 2rem 2rem calc(2.5rem + env(safe-area-inset-bottom));
  }

  .light-body {
    width: 100%;
    max-width: 380px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 1.5rem;
    text-align: center;
  }

  .light-header {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    align-items: center;
  }
  .light-title {
    margin: 0;
    font-size: 1.375rem;
    font-weight: 600;
    color: var(--m3c-on-surface);
  }
  .light-title strong {
    color: var(--m3c-primary);
    font-weight: 700;
  }
  .light-sub {
    margin: 0;
    font-size: 0.875rem;
    line-height: 1.5;
    color: var(--m3c-on-surface-variant);
  }

  /* botão branco com borda — neutro, deixa o Google logo falar */
  .google-btn {
    width: 100%;
    min-height: 52px;
    padding: 0 1.5rem;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.75rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    border: 1.5px solid var(--m3c-outline);
    border-radius: 12px;
    font-size: 0.9375rem;
    font-weight: 600;
    cursor: pointer;
    transition:
      background 120ms ease,
      box-shadow 120ms ease,
      border-color 120ms ease;
    box-shadow: 0 1px 4px color-mix(in srgb, black 8%, transparent);
  }
  .google-btn:hover:not(:disabled) {
    background: var(--m3c-surface-container-low);
    border-color: var(--m3c-primary);
    box-shadow: 0 2px 12px color-mix(in srgb, black 12%, transparent);
  }
  .google-btn:focus-visible {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 2px;
  }
  .google-btn:disabled {
    opacity: 0.65;
    cursor: not-allowed;
  }

  .g-logo {
    width: 20px;
    height: 20px;
    flex-shrink: 0;
  }

  .light-hint {
    margin: 0;
    font-size: 0.75rem;
    color: var(--m3c-on-surface-variant);
    opacity: 0.7;
    text-align: center;
  }

  /* ════════════════════════════════
     DESKTOP: lado a lado
  ════════════════════════════════ */
  @media (min-width: 768px) {
    .root {
      flex-direction: row;
    }

    .panel-dark {
      flex: none;
      width: 42%;
      min-height: calc(100dvh - var(--ambiente-faixa-altura, 0px));
      padding: 2.5rem;
      gap: 0;
      justify-content: space-between;
    }

    .dark-logo img {
      width: 44px;
      height: 44px;
    }
    .dark-title {
      font-size: clamp(1.75rem, 3vw, 2.5rem);
    }
    .videira {
      bottom: calc(2.5rem + 1.5rem);
      right: -20%;
      width: 150%;
    }

    .panel-light {
      flex: 1;
      padding: 2.5rem clamp(2rem, 6vw, 5rem);
    }

    .light-body {
      gap: 2rem;
    }

    .light-title {
      font-size: 1.75rem;
    }
  }
</style>
