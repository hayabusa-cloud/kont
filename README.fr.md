[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/kont.svg)](https://pkg.go.dev/code.hybscloud.com/kont)
[![Benchmarks](https://github.com/hayabusa-cloud/kont/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/kont/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/kont/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/kont)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | **Français**

# kont

`kont` propose des continuations délimitées et des effets algébriques pour Go.

## Présentation

`kont` est un paquet Go qui sépare les opérations demandées par un calcul du code qui les traite. Une opération décrit ce dont le calcul a besoin. Sa continuation indique comment utiliser la réponse.

Dans l’[exemple de recherche](#schémas-pratiques), le cache indique que le nœud principal est `node-7`, mais ne contient pas son adresse. Une [suspension](agents/drive-effects.md) conserve la requête en attente et sa continuation. Dès que l’adresse arrive, l’appelant reprend le calcul sans répéter la première recherche.

`Cont` représente les continuations par des fonctions Go. `Expr` utilise des cadres explicites que `kont` évalue de façon itérative. Dans les deux cas, vous pouvez traiter les opérations de façon synchrone ou avancer une opération à la fois.

### Fondements théoriques

| Concept                    | Référence                | Implémentation                       |
|----------------------------|--------------------------|--------------------------------------|
| Monade de continuation     | Moggi (1989)             | `Cont[R, A]`                         |
| Continuations délimitées   | Danvy & Filinski (1990)  | `Shift`, `Reset`                     |
| Effets algébriques         | Plotkin & Pretnar (2009) | `Op`, `Handler`, `Perform`, `Handle` |
| Types affines              | Walker & Watkins (2001)  | `Affine[R, A]`                       |
| Représentation des monades | Filinski (1994)          | `Reify`, `Reflect`                   |
| Défonctionnalisation       | Reynolds (1972)          | `Expr[A]`, `Frame`                   |

## Installation

```bash
go get code.hybscloud.com/kont
```

Nécessite Go 1.27+.

## Types principaux

| Type                          | Rôle                                                                        |
|-------------------------------|-----------------------------------------------------------------------------|
| `Cont[R, A]`                  | Calcul CPS : `func(func(A) R) R`                                            |
| `Eff[A]`                      | Calcul avec effets : alias de type pour `Cont[Resumed, A]`                  |
| `Pure`                        | Élève une valeur dans `Eff` avec inférence de types complète                |
| `Expr[A]`                     | Calcul défonctionnalisé avec des cadres de continuation explicites           |
| `Shift`/`Reset`               | Opérateurs de contrôle délimité                                             |
| `Op[O Op[O, A], A]`           | Interface d'opération d'effet F-bornée                                      |
| `Handler[H Handler[H, R], R]` | Interface de gestionnaire d'effets F-bornée                                 |
| `Either[E, A]`                | Type somme pour la gestion des erreurs                                      |
| `Affine[R, A]`                | Continuation à usage unique                                                 |
| `Suspension[A]`               | Opération en attente et sa continuation à usage unique                      |
| `Erased`                      | Alias de type pour `any` marquant les valeurs à type effacé dans les cadres |
| `Reify`/`Reflect`             | Pont : Cont ↔ Expr (Filinski 1994)                                          |
| `StepIndex`                   | Niveau fini d'approximation pour les interprétations step-indexed           |

## Utilisation de base

Chaque exemple Go constitue le corps d’une fonction distincte. Importez `fmt` et `code.hybscloud.com/kont`.

`Run` passe la continuation identité à un `Cont[A, A]`. Pour une `Expr[A]` sans effets, utilisez `RunPure`. Pour traiter les effets de façon synchrone, utilisez un exécuteur standard, `Handle` ou `HandleExpr`. Si la réponse peut arriver plus tard, utilisez `Step` ou `StepExpr`.

### Return et Run

```go
m := kont.Return[int](42)
fmt.Println(kont.Run(m)) // 42
```

### Bind (composition monadique)

```go
m := kont.Bind(
	kont.Return[int](21),
	func(x int) kont.Cont[int, int] {
		return kont.Return[int](x * 2)
	},
)
fmt.Println(kont.Run(m)) // 42
```

### Shift et Reset

`Reset` exécute immédiatement un calcul pur et conserve le résultat pour le réutiliser. `Shift` capture la continuation jusqu’à `Reset`. Ici, `k` double son argument, donc `k(1) + k(10)` donne `2 + 20`.

```go
m := kont.Reset[int](
	kont.Bind(
		kont.Shift[int, int](func(k func(int) int) int {
			return k(1) + k(10)
		}),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x * 2)
		},
	),
)
fmt.Println(kont.Run(m)) // 22
```

`Reset` déclenche un `panic` si une opération reste sans gestionnaire. Si `m` peut se suspendre, utilisez `kont.Reflect(kont.Reify(m))` pour transmettre l’opération à l’exécuteur englobant. Une capture en attente et ses copies partagent une seule exécution.

### Un gestionnaire personnalisé

Intégrez `kont.Phantom[string]` à `Lookup` pour indiquer que la réponse attendue est une chaîne. Le calcul `size` renvoie un `int`. Si le nom figure dans le cache, `(name, true)` reprend le calcul avec ce nom pour que `Map` en compte les octets. Sinon, `(-1, false)` renvoie immédiatement le résultat final.

```go
type Lookup struct {
	kont.Phantom[string]
	Key string
}
primary := kont.Perform(Lookup{Key: "primary"})
size := kont.Map(primary, func(name string) int { return len(name) })

cache := map[string]string{"primary": "node-7"}
handler := kont.HandleFunc[int](func(op kont.Operation) (kont.Resumed, bool) {
	name, ok := cache[op.(Lookup).Key]
	if !ok {
		return -1, false
	}
	return name, true
})

fmt.Println(kont.Handle(size, handler)) // 6
delete(cache, "primary")
fmt.Println(kont.Handle(size, handler)) // -1
```

## Effets standards

### State (état)

```go
comp := kont.GetState(func(s int) kont.Eff[int] {
	return kont.PutState(s+10, kont.Perform(kont.Get[int]{}))
})
result, state := kont.RunState[int, int](0, comp)
fmt.Println(result, state) // 10 10
```

### Reader (lecteur)

```go
type Config struct{ BaseURL string }
config := Config{BaseURL: "https://example.org"}
comp := kont.AskReader(func(cfg Config) kont.Eff[string] {
	return kont.Pure(cfg.BaseURL)
})
fmt.Println(kont.RunReader(config, comp)) // https://example.org
```

### Writer (écrivain)

```go
comp := kont.TellWriter("log message", kont.Pure(42))
result, logs := kont.RunWriter[string, int](comp)
fmt.Println(result, logs) // 42 [log message]
```

### Error (erreur)

```go
comp := kont.CatchError[string, int](
	kont.ThrowError[string, int]("error"),
	func(err string) kont.Eff[int] {
		return kont.Pure(0)
	},
)
result := kont.RunError[string, int](comp)
fmt.Println(result.GetRight()) // 0 true
```

## Évaluation pas à pas

`Step` exécute un `Eff[A]` et `StepExpr` une `Expr[A]` jusqu’à la prochaine demande d’opération ou à la fin du calcul. Une suspension `nil` indique que le calcul est terminé. Si le `Resumed` final vaut `nil`, le résultat est la valeur zéro de `A`, qui peut elle-même valoir `nil` si `A` est un pointeur ou une interface.

Cherchez d’abord le nom du nœud principal, puis son adresse. Conservez le pointeur `*Suspension` de chaque requête en attendant sa réponse. Même si `second` attend déjà l’adresse, une réponse en double à la requête `primary` doit toujours être transmise à `first`.

```go
type Lookup struct {
	kont.Phantom[string]
	Key string
}
lookup := func(key string) kont.Eff[string] {
	return kont.Perform(Lookup{Key: key})
}
resolve := kont.Bind(lookup("primary"), lookup)

_, first := kont.Step(resolve)
fmt.Println(first.Op().(Lookup).Key) // primary
_, second := first.Resume("node-7")
fmt.Println(second.Op().(Lookup).Key) // node-7

_, _, accepted := first.TryResume("node-8")
fmt.Println(accepted) // false
address, next := second.Resume("192.0.2.7")
fmt.Println(address, next == nil) // 192.0.2.7 true
```

Partagez le pointeur renvoyé. Ne copiez jamais la structure `Suspension`. Vous pouvez consulter `Op()` plusieurs fois. Un seul appel à `Resume`, `TryResume`, `Discard` ou `TryDiscard` peut consommer la suspension. En cas de réutilisation, `Resume` déclenche une panique et `TryResume` renvoie `ok == false`. Utilisez `TryDiscard` si seul l’appelant qui réussit à abandonner la suspension doit signaler l’expiration du délai.

Vérifiez `ok` avant d’interpréter les autres résultats. Ici, l’appelant répond à deux demandes de vidage de tampon en fournissant une erreur `nil` dans les deux cas. Seule la première réponse termine le calcul, car l’appelant a déjà abandonné la seconde suspension.

```go
type Flush struct{ kont.Phantom[error] }
flush := kont.ExprPerform(Flush{})

_, live := kont.StepExpr(flush)
err, next, ok := live.TryResume(nil)
fmt.Println(err, next, ok) // <nil> <nil> true
fmt.Println(live.TryDiscard()) // false

_, abandoned := kont.StepExpr(flush)
fmt.Println(abandoned.TryDiscard()) // true
err, next, ok = abandoned.TryResume(nil)
fmt.Println(err, next, ok) // <nil> <nil> false
```

Dans un modèle indexé par étapes, `StepIndex` représente le nombre d’étapes dont dispose encore l’appelant pour examiner un préfixe fini du calcul. Il ne modifie pas le comportement de `Step`, `StepExpr` ou `Suspension` à l’exécution.

[Exemples exécutables](example_step_test.go) · [Gestion d’une suspension](agents/drive-effects.md) · [Preuves sur l’évaluation pas à pas et la propriété de la suspension](proofs/README.md)

## Effets composés

Chaque exécuteur traite plusieurs familles d’effets à la fois. Les deux exécuteurs qui gèrent les erreurs renvoient l’état atteint avant l’erreur même si le résultat est `Left`.

```go
read := kont.Perform(kont.Get[int]{})
load := kont.AskReader(func(n int) kont.Eff[int] {
	return kont.PutState(n, read)
})
value, state := kont.RunStateReader(0, 3, load)
fmt.Println(value, state) // 3 3

fail := kont.ThrowError[string, int]("full")
outcome, state := kont.RunStateError[int, string](0, kont.PutState(4, fail))
fmt.Println(outcome.IsLeft(), state) // true 4

logged := kont.TellWriter("read", read)
value, state, logs := kont.RunStateWriter[int, string](5, logged)
fmt.Println(value, state, logs) // 5 5 [read]

checked := kont.Bind(load, func(n int) kont.Eff[int] {
	if n > 3 {
		return fail
	}
	return kont.Pure(n)
})
outcome, state = kont.RunReaderStateError[int, int, string](4, 0, checked)
fmt.Println(outcome.IsLeft(), state) // true 4
```

Tous les exécuteurs composés disposent d’équivalents `Expr` (`RunStateReaderExpr`, `RunStateErrorExpr`, `RunStateWriterExpr`, `RunReaderStateErrorExpr`).

## Sécurité des ressources

### Bracket

`Bracket` exécute `use` sous `RunError`. Traitez les autres familles d’effets dans `use`. Si `use` se termine normalement ou lève un `Throw[E]` du type attendu, `Bracket` appelle `release`. Si une panique Go se propage hors de `use`, cet appel est omis.

Ici, `use` copie les octets dans une chaîne avant que `release` ne remette le tampon à zéro.

```go
buf := []byte("abc")
work := kont.Bracket[string](
	kont.Pure(buf),
	func(b []byte) kont.Eff[struct{}] {
		clear(b)
		return kont.Pure(struct{}{})
	},
	func(b []byte) kont.Eff[string] {
		return kont.Pure(string(b))
	},
)
result, pending := kont.Step(work)
fmt.Println(pending == nil, buf) // true [0 0 0]
fmt.Println(result.GetRight())   // abc true
```

### OnError

Si le nettoyage réussit, `OnError` propage l’erreur initiale. Si le nettoyage lève une autre erreur du même type, celle-ci remplace l’erreur initiale.

```go
body := kont.ThrowError[string, int]("short read")
work := kont.OnError(body, func(reason string) kont.Eff[struct{}] {
	fmt.Println("cleanup", reason) // cleanup short read
	return kont.Pure(struct{}{})
})
result := kont.RunError[string](work)
fmt.Println(result.GetLeft()) // short read true
```

## Évaluation défonctionnalisée

`Expr` représente les continuations par des cadres. L’évaluateur parcourt les liens entre les cadres intégrés de façon itérative, y compris lors de l’abandon de chaînes imbriquées de `Reify`/`Reflect`. La reprise à travers des ponts imbriqués peut utiliser la pile d’appels de Go. La construction des cadres, les fonctions de rappel, l’encapsulation de valeurs dans des interfaces et un pool vide peuvent entraîner des allocations.

### Return et Map

Appliqués au résultat de `ExprReturn`, `ExprMap` et `ExprBind` appellent immédiatement la fonction fournie. Ici, la multiplication a lieu avant l’appel à `RunPure`.

```go
c := kont.ExprReturn(42)
c = kont.ExprMap(c, func(x int) int { return x * 2 })
fmt.Println(kont.RunPure(c)) // 84
```

### Bind (chaînage monadique)

```go
c := kont.ExprBind(kont.ExprReturn(10), func(x int) kont.Expr[string] {
	return kont.ExprReturn(fmt.Sprintf("value=%d", x))
})
fmt.Println(kont.RunPure(c)) // value=10
```

### Pipeline multi-étapes

```go
c := kont.ExprReturn(1)
c = kont.ExprBind(c, func(x int) kont.Expr[int] {
	return kont.ExprReturn(x + 1)
})
c = kont.ExprMap(c, func(x int) int { return x * 3 })
c = kont.ExprBind(c, func(x int) kont.Expr[int] {
	return kont.ExprMap(kont.ExprReturn(x), func(y int) int { return y + 10 })
})
fmt.Println(kont.RunPure(c)) // 16
```

### Then (séquencement avec abandon)

```go
first := kont.ExprReturn("ignored")
second := kont.ExprReturn(42)
c := kont.ExprThen(first, second)
fmt.Println(kont.RunPure(c)) // 42
```

### Effets Expr

Combinez `ExprPerform` avec `ExprBind`, `ExprThen` ou `ExprMap`. Les exécuteurs standard de `Expr` traitent les mêmes familles d’effets que ceux de `Cont`. Pour utiliser votre propre gestionnaire, appelez `HandleExpr`.

```go
comp := kont.ExprBind(kont.ExprPerform(kont.Get[int]{}), func(s int) kont.Expr[int] {
	return kont.ExprThen(kont.ExprPerform(kont.Put[int]{Value: s + 10}),
		kont.ExprPerform(kont.Get[int]{}))
})
result, state := kont.RunStateExpr[int, int](0, comp)
fmt.Println(result, state) // 10 10
```

```go
comp := kont.ExprBind(kont.ExprPerform(kont.Ask[string]{}), func(env string) kont.Expr[string] {
	return kont.ExprReturn(env)
})
result := kont.RunReaderExpr[string, string]("hello", comp)
fmt.Println(result) // hello
```

```go
comp := kont.ExprThen(kont.ExprPerform(kont.Tell[string]{Value: "log"}),
	kont.ExprReturn(42))
result, logs := kont.RunWriterExpr[string, int](comp)
fmt.Println(result, logs) // 42 [log]
```

```go
result := kont.RunErrorExpr[string, int](kont.ExprThrowError[string, int]("fail"))
fmt.Println(result.GetLeft()) // fail true
```

### Construction directe des cadres

Si vous construisez les cadres directement, veillez à ce que chaque assertion de type corresponde à la valeur reçue par le cadre.

```go
expr := kont.Expr[int]{
	Value: 5,
	Frame: &kont.MapFrame[kont.Erased, kont.Erased]{
		F:    func(v kont.Erased) kont.Erased { return v.(int) * 10 },
		Next: kont.ReturnFrame{},
	},
}
fmt.Println(kont.RunPure(expr)) // 50
```

## Pont : Reify / Reflect

`Reify(m)` exécute `m` avec la continuation identité. `StepExpr(Reify(m))` et `Step(m)` observent la même valeur de retour ou la même première opération. Si `Reify` atteint une opération, l’expression `Expr` renvoyée et ses copies partagent une seule exécution. Pour en lancer une autre, appelez de nouveau `Reify` sur un `Cont` réutilisable.

```go
// Cont → Expr
cont := kont.GetState(func(s int) kont.Eff[int] {
	return kont.Pure(s * 2)
})
expr := kont.Reify(cont)
result, state := kont.RunStateExpr[int, int](5, expr)
fmt.Println(result, state) // 10 5
```

`Reflect` transmet la valeur finale de l’expression à la continuation de l’appelant. La fonction passée à `Shift` ou à `Suspend` peut omettre d’appeler sa continuation, l’appeler plusieurs fois ou utiliser la valeur qu’elle renvoie. Dans ces cas, `Reflect(Reify(m))` peut se comporter différemment de `m` dans `Map` ou `Bind`.

```go
// Expr → Cont
expr := kont.ExprBind(kont.ExprPerform(kont.Get[int]{}), func(s int) kont.Expr[int] {
	return kont.ExprReturn(s * 2)
})
cont := kont.Reflect(expr)
result, state := kont.RunState[int, int](5, cont)
fmt.Println(result, state) // 10 5
```

## Schémas pratiques

Les deux recherches peuvent aussi s’écrire avec `Expr`. L’appelant répond à partir du cache jusqu’à ce qu’une clé manque. Conservez la suspension en attendant la réponse. Ici, l’adresse de `node-7` arrive plus tard.

```go
type Lookup struct {
	kont.Phantom[string]
	Key string
}
lookup := func(key string) kont.Expr[string] {
	return kont.ExprPerform(Lookup{Key: key})
}
resolve := kont.ExprBind(lookup("primary"), lookup)

cache := map[string]string{"primary": "node-7"}
address, pending := kont.StepExpr(resolve)
for pending != nil {
	reply, hit := cache[pending.Op().(Lookup).Key]
	if !hit {
		break
	}
	address, pending = pending.Resume(reply)
}

if pending != nil {
	fmt.Println(pending.Op().(Lookup).Key) // node-7
	address, pending = pending.Resume("192.0.2.7")
}
fmt.Println(address, pending == nil) // 192.0.2.7 true
```

Avec [`Bracket`](#bracket), l’appelant traite les opérations de `acquire` et de `release`. Répondez à `Borrow` avec le numéro d’emplacement `7`. Malgré l’échec de `use`, l’opération suivante est `Release` pour ce même emplacement. Confirmez la libération avec `struct{}{}` pour obtenir le résultat final `Either[string, int]`.

```go
type Borrow struct{ kont.Phantom[int] }
type Release struct {
	kont.Phantom[struct{}]
	ID int
}

work := kont.Bracket[string](
	kont.Perform(Borrow{}),
	func(id int) kont.Eff[struct{}] {
		return kont.Perform(Release{ID: id})
	},
	func(id int) kont.Eff[int] {
		return kont.ThrowError[string, int]("bad frame")
	},
)
_, borrow := kont.Step(work)
_, release := borrow.Resume(7)
fmt.Println(release.Op().(Release).ID) // 7

outcome, next := release.Resume(struct{}{})
fmt.Println(next == nil)       // true
fmt.Println(outcome.GetLeft()) // bad frame true
```

Un abandon réussi libère les cadres de continuation et ignore les rappels en attente, y compris les étapes restantes de `release`. Si `TryDiscard` renvoie `false`, un autre appel a déjà consommé la suspension et son rappel peut encore s’exécuter. Confiez les opérations de nettoyage obligatoires à un responsable indépendant. L’abandon d’une suspension n’annule pas les opérations d’E/S externes et n’indique pas quand un tampon peut être réutilisé en toute sécurité.

## Mesures de performance

Depuis le répertoire du module, lancez les mesures avec `GOMAXPROCS=1`.

```sh
go test -run='^$' -bench='^(BenchmarkWarmCycle|BenchmarkStepProtocol)$' -benchmem -cpu=1 -benchtime=200ms -count=10 -timeout=120s .
```

Chaque itération de `WarmCycle` exécute quatre formes d’expression avec le même pool préchauffé. La réutilisation, la construction suivie de l’exécution, l’arrêt anticipé par le gestionnaire et l’abandon sont mesurés séparément. Chaque itération de `StepProtocol` mène à terme un échange `Get → Put → Get` avec un seul propriétaire, en Go écrit à la main, avec `Step(cont)`, avec `StepExpr(Reify(cont))` ou avec `StepExpr` sur une `Expr` réutilisable. Pour comparer deux révisions, gardez la même machine, la même version de Go et les mêmes réglages du ramasse-miettes, puis comparez les résultats avec `benchstat`.

## Références

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*. 717–740. https://doi.org/10.1145/800194.805852
- Eugenio Moggi. 1989. Computational Lambda-Calculus and Monads. In *Proc. 4th Annual Symposium on Logic in Computer Science (LICS '89)*. 14–23. https://doi.org/10.1109/LICS.1989.39155
- Olivier Danvy and Andrzej Filinski. 1990. Abstracting Control. In *Proc. 1990 ACM Conference on LISP and Functional Programming (LFP '90)*. 151–160. https://doi.org/10.1145/91556.91622
- Andrzej Filinski. 1994. Representing Monads. In *Proc. 21st ACM SIGPLAN-SIGACT Symposium on Principles of Programming Languages (POPL '94)*. 446–457. https://doi.org/10.1145/174675.178047
- David Walker and Kevin Watkins. 2001. On Regions and Linear Types (Extended Abstract). In *Proc. 6th ACM SIGPLAN International Conference on Functional Programming (ICFP '01)*. 181–192. https://doi.org/10.1145/507635.507658
- Gordon D. Plotkin and John Power. 2002. Notions of Computation Determine Monads. In *Proc. 5th International Conference on Foundations of Software Science and Computation Structures (FoSSaCS '02)*. LNCS 2303, 342–356. https://doi.org/10.1007/3-540-45931-6_24
- Gordon D. Plotkin and Matija Pretnar. 2009. Handlers of Algebraic Effects. In *Proc. 18th European Symposium on Programming (ESOP '09)*. LNCS 5502, 80–94. https://doi.org/10.1007/978-3-642-00590-9_7
- Ohad Kammar, Sam Lindley, and Nicolas Oury. 2013. Handlers in Action. In *Proc. 18th ACM SIGPLAN International Conference on Functional Programming (ICFP '13)*. 145–158. https://doi.org/10.1145/2500365.2500590
- Gordon D. Plotkin and Matija Pretnar. 2013. Handling Algebraic Effects. *Logical Methods in Computer Science* 9, 4 ( Dec. 2013), Paper 23, 36 pages. https://arxiv.org/abs/1312.1399
- Daniel Hillerström and Sam Lindley. 2018. Shallow Effect Handlers. In *Proc. 16th Asian Symposium on Programming Languages and Systems (APLAS '18)*. LNCS 11275, 415–435. https://homepages.inf.ed.ac.uk/slindley/papers/shallow-extended.pdf
- Daniel Hillerström, Sam Lindley, and Robert Atkey. 2020. Effect Handlers via Generalised Continuations. *Journal of Functional Programming* 30 (2020), e5. https://bentnib.org/handlers-cps-journal.pdf
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. In *Proc. 53rd ACM SIGPLAN Symposium on Principles of Programming Languages (POPL '26)*. https://arxiv.org/abs/2507.10301

## Licence

Licence MIT. Voir [LICENSE](LICENSE) pour les détails.

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
