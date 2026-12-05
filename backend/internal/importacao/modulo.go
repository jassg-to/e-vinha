package importacao

import (
	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Fonte identifica qual das três fontes está sendo importada — conjunto
// FECHADO (Architect.md §D1). "--fonte" só aceita um destes três valores.
type Fonte string

const (
	FonteAlmoco      Fonte = "almoco"
	FonteAtendimento Fonte = "atendimento"
	FonteMembros     Fonte = "membros"
)

// FontesValidas é o conjunto fechado de Fonte, na ordem canônica de
// exibição (mensagens de erro, --fonte inválida).
var FontesValidas = []Fonte{FonteAlmoco, FonteAtendimento, FonteMembros}

// FonteValida confere se s é uma das três fontes conhecidas.
func FonteValida(s string) (Fonte, bool) {
	for _, f := range FontesValidas {
		if string(f) == s {
			return f, true
		}
	}
	return "", false
}

// DescritorColecao é UMA coleção (ou subcoleção lida/apagada por collection
// group) que pertence ao módulo de uma fonte — o inventário do reset
// (Architect.md §D2/§D3).
type DescritorColecao struct {
	// Caminho é só documentação humana (ex. "eventos/{id}/reservas/{id}") —
	// NUNCA usado para montar uma query. reset.go/catalogo.go usam Colecao/
	// CollectionGroup diretamente.
	Caminho string
	// Colecao é o nome da coleção: de TOPO se CollectionGroup==false, nome
	// de SUBCOLEÇÃO (consumido via fs.CollectionGroup(Colecao)) se true.
	Colecao string
	// CollectionGroup marca uma subcoleção lida/apagada via collection
	// group, não por travessia pai→filho (Architect.md §D3, harden R1-W5) —
	// pega também subdocumento órfão cujo pai já não existe.
	CollectionGroup bool
	// EntityType é o literal gravado em audit.Data ao apagar um documento
	// desta coleção no reset (Architect.md §D3).
	EntityType string
}

// DescritoresPorFonte é o inventário central de "o que cada fonte apaga" —
// construído SÓ com as constantes EXPORTADAS pelos pacotes de domínio
// (Architect.md §D2). Nenhum literal de nome de coleção aparece aqui fora
// deste mapa; TestModulos_InventarioCobreTodaColecaoDeDominio prova que
// nenhuma constante de coleção dos três pacotes de domínio ficou de fora.
//
// Atendimento apaga cinco coleções, não só as duas que o importador escreve
// (agendamentos/passes): prescricoes/inscricoesServicoMensal/servicosMensais
// referenciam agendamentos ou dependem de inscrições, e ficariam órfãs ou
// mentirosas se sobrevivessem ao reset (Architect.md §D2, "por que
// Atendimento apaga também o que o importador nunca escreve").
var DescritoresPorFonte = map[Fonte][]DescritorColecao{
	FonteAlmoco: {
		{Caminho: "eventos/{id}", Colecao: almoco.EventosCollection, EntityType: "evento"},
		{Caminho: "eventos/{id}/reservas/{id}", Colecao: almoco.ReservasSubcollection, CollectionGroup: true, EntityType: "reserva"},
		{Caminho: "eventos/{id}/produtos/{id}", Colecao: almoco.ProdutosSubcollection, CollectionGroup: true, EntityType: "produto"},
		// Compras de emergência (lancamento-almoco D5, Critic R2-B2): sem este descritor o reset
		// do Almoço deixaria eventos/{id}/compras órfãs. Nenhuma outra subcoleção se chama
		// "compras", então o collection group é seguro.
		{Caminho: "eventos/{id}/compras/{id}", Colecao: almoco.ComprasSubcollection, CollectionGroup: true, EntityType: "compra"},
	},
	FonteAtendimento: {
		{Caminho: "agendamentos/{id}", Colecao: atendimento.Collection, EntityType: "agendamento"},
		{Caminho: "passes/{id}", Colecao: atendimento.CollectionPasses, EntityType: "passe"},
		{Caminho: "prescricoes/{id}", Colecao: atendimento.CollectionPrescricoes, EntityType: "prescricao"},
		{Caminho: "inscricoesServicoMensal/{id}", Colecao: atendimento.CollectionInscricoes, EntityType: "inscricaoServicoMensal"},
		{Caminho: "servicosMensais/{tipo}_{periodo}", Colecao: atendimento.CollectionServicos, EntityType: "servicoMensal"},
	},
	FonteMembros: {
		{Caminho: "membros/{id}", Colecao: membros.Collection, EntityType: "membro"},
	},
}

// CollectionImportacaoControle é o nome da coleção de controle do
// importador — trava, ator, ultimaCarga_<fonte> (Architect.md §D8/§D11,
// §Modelo de dados). Só backend: o deny-all padrão das security rules já a
// protege do cliente, sem regra nova.
const CollectionImportacaoControle = "importacaoControle"

// colecoesNuncaApagadas é o conjunto fechado de coleções de topo que nenhum
// reset toca, qualquer que seja a fonte (Architect.md §D2): pessoas/users/
// audit/importacoes são de plataforma; importacaoControle é o próprio
// mecanismo de controle do importador.
var colecoesNuncaApagadas = map[string]bool{
	pessoas.Collection:           true,
	"users":                      true,
	"audit":                      true,
	collectionImportacoes:        true,
	CollectionImportacaoControle: true,
}

// colecoesDeTopoConhecidas devolve o conjunto FECHADO de nomes de coleção de
// TOPO que uma execução em produção pode encontrar sem abortar (Barreira
// 5b, Architect.md §D10): a união das coleções de topo (CollectionGroup ==
// false) de todos os descritores + as nunca apagadas. Subcoleções
// (CollectionGroup == true) não entram — elas nunca aparecem como resultado
// de fs.Collections(ctx) (Firestore só lista coleções de TOPO por esse
// método).
func colecoesDeTopoConhecidas() map[string]bool {
	conhecidas := make(map[string]bool, len(colecoesNuncaApagadas)+8)
	for nome := range colecoesNuncaApagadas {
		conhecidas[nome] = true
	}
	for _, descs := range DescritoresPorFonte {
		for _, d := range descs {
			if !d.CollectionGroup {
				conhecidas[d.Colecao] = true
			}
		}
	}
	return conhecidas
}
