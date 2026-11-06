// Package audit centraliza o registro de auditoria compartilhado entre módulos.
// O shape do documento é genérico: targetId carrega o id da entidade alvo
// (pessoaId, eventoId, produtoId, etc.) e entityType discrimina o tipo ("pessoa"|"evento"|"produto").
package audit

import "time"

// Collection é o nome da coleção Firestore de auditoria.
const Collection = "audit"

// Data monta o mapa gravado na coleção de auditoria.
// targetID é o id da entidade alvo (genérico); entityType discrimina o tipo.
// actorPessoaID e actorNome (D8) são a Pessoa autora da ação — nunca o UID do
// login — e o nome é snapshot no momento da ação: a tela de auditoria mostra
// gente sem N leituras de pessoas no render, e o registro não muda de sentido
// se a pessoa for renomeada ou mesclada depois. actorUid/targetUid (era o shape
// antigo, ancorado no login) não têm caminho de leitura — corte de formato, não
// migração (D10).
func Data(actorPessoaID, actorNome, entityType, targetID, action string) map[string]interface{} {
	return map[string]interface{}{
		"actorPessoaId": actorPessoaID,
		"actorNome":     actorNome,
		"entityType":    entityType,
		"targetId":      targetID,
		"action":        action,
		"timestamp":     time.Now().UTC(),
	}
}
