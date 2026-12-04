// See https://kit.svelte.dev/docs/types#app
// teste de canal de preview (descartável)
declare global {
	namespace App {
		// interface Error {}
		// interface Locals {}
		// interface PageData {}
		// interface Platform {}
	}

	interface ImportMetaEnv {
		/** "prod" | "test" | "local"; ausente ou outro valor = "não identificado" (AD-074). */
		readonly VITE_AMBIENTE?: string;
	}
}

export {};
