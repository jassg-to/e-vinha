<script lang="ts">
  import { formatCAD } from "$lib/format";
  import StatusBadge from "./StatusBadge.svelte";

  type Props = {
    pago: boolean;
    parcial?: boolean;
    saldo?: number;
    total?: number;
  };

  let { pago, parcial = false, saldo, total }: Props = $props();

  let badgeStatus = $derived(
    pago ? "sucesso" : parcial ? "alerta" : "neutro",
  ) as "sucesso" | "alerta" | "neutro";

  let badgeLabel = $derived.by(() => {
    if (pago) return "Pago";
    if (parcial && saldo != null && total != null)
      return `Parcial — deve ${formatCAD(saldo)} de ${formatCAD(total)}`;
    if (total != null) return `A pagar: ${formatCAD(total)}`;
    return "Não pago";
  });
</script>

<StatusBadge status={badgeStatus} label={badgeLabel} />
