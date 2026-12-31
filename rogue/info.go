package rogue

import (
	"math"
	"slices"
	"strings"
)

// commandInfo shows what an item is and does; it costs no turn.
const commandInfo = "説明"

// promptInfo shows the description of an item: any answer closes it.
const promptInfo = "info"

// effectTexts say what each effect does, by the category of the item
// ("%d" is its strength).
var effectTexts = map[Effect]string{
	EffectStrength:       phrase("ちからが %d 上がる。"),
	EffectRegen:          phrase("HP の回復が 2 倍速くなる（お腹も 2 倍速く減る）。"),
	EffectSenseEnemy:     phrase("%d マス以内の敵の居場所が分かる。"),
	EffectSenseItem:      phrase("フロアの道具の場所が分かる。"),
	EffectSenseStairs:    phrase("%d マス以内の階段の場所が分かる。"),
	EffectEyeDrops:       phrase("フロアの罠と、道具に化けたものが見える。目つぶしも治る。"),
	EffectMaxHP:          phrase("最大 HP が %d 上がる。"),
	EffectSwap:           phrase("魔法弾の当たった敵と、場所が入れ替わる。"),
	EffectMaxFull:        phrase("最大満腹度が %d 上がる（200 まで）。"),
	EffectLessFull:       phrase("最大満腹度が %d 下がる（50 未満にはならない）。"),
	EffectRevive:         phrase("持っていると（壺の中は除く）、倒れたときに一度だけ HP が全回復して生き返る（未識別でも、口封じでも）。飲んでも何も起こらない。"),
	EffectFire:           phrase("正面に炎を吐き、最初に当たった敵に %d 前後のダメージ（防御力は関係ない）。投げて当てると、その半分のダメージ。"),
	EffectHeal:           phrase("HP が %d 回復する。HP が満タンなら最大 HP が上がる。"),
	EffectLight:          phrase("フロア全体が明るくなり、地形と道具と敵が見える。"),
	EffectDrain:          phrase("フロアの水路の水がかれて、歩けるようになる。"),
	EffectUncurse:        phrase("持ち物 1 つの呪いを解く。ラッキーなら持ち物すべて。"),
	EffectMoreSlots:      phrase("選んだ武器か盾の印の枠を 1 つ増やす（10 まで）。"),
	EffectEraseSeal:      phrase("選んだ印を 1 つ消す（素の能力は消えない）。"),
	EffectUpWeapon:       phrase("選んだ武器の修正値が %d 上がり、呪いが解ける。ラッキーならさらに 2 上がる。"),
	EffectUpShield:       phrase("選んだ盾の修正値が %d 上がり、呪いが解ける。ラッキーならさらに 2 上がる。"),
	EffectIdentify:       phrase("持ち物を 1 つ識別する。ラッキーなら持ち物すべて。"),
	EffectRecruit:        phrase("魔法弾が当たった敵を仲間にする（店主と番犬には効かない）。投げて当てても、同じように仲間にする。"),
	EffectBlowAway:       phrase("魔法弾が当たった敵を 10 マス吹き飛ばす。"),
	EffectFood:           phrase("満腹度が %d 回復する。"),
	EffectGrilled:        phrase("満腹度と HP が %d 回復する。腐らない。"),
	EffectRotten:         phrase("満腹度が %d 回復するが、混乱、鈍足、睡眠のどれかになる。"),
	EffectKeep:           phrase("入れた道具をしまっておける。「見る」で中の道具を使える。"),
	EffectNoRust:         phrase("装備している武器と盾がサビない。"),
	EffectNoTheft:        phrase("道具もお金も盗まれず、荒らされない。"),
	EffectNoSleep:        phrase("眠らされない。"),
	EffectNoConfuse:      phrase("混乱しない。"),
	EffectNoCurse:        phrase("持ち物が呪われない（呪いの罠、呪いをかける敵）。"),
	EffectNoBlind:        phrase("目つぶしにならない。"),
	EffectNoSeal:         phrase("口を封じられない。"),
	EffectNoWeak:         phrase("攻撃力や防御力を下げられない。"),
	EffectHungry:         phrase("お腹が 2 倍速く減るが、攻撃で与えるダメージが %d%% 増える。"),
	EffectDrops:          phrase("倒した敵が道具を落とす確率が %d%% 上がるが、ときどき持ち物を足元に落とす。"),
	EffectGoldLeak:       phrase("ときどき所持金の %d%% 以上（床に落ちているお金の最大額まで）を足元に落とす。拾えば投げられる。"),
	EffectSmallStomach:   phrase("敵の通常攻撃で受けるダメージが %d%% 減るが、最大満腹度が 25 下がる。"),
	EffectCritTaken:      phrase("敵の攻撃が %d%% の確率で痛恨の一撃（1.5 倍）になる。"),
	EffectCall:           phrase("フロアの敵がすべて寄ってきて、敵の湧く速さも 2 倍になる。"),
	EffectLeap:           phrase("毎ターン %d%% の確率で、フロアのどこかへ飛ぶ。"),
	EffectBlast:          phrase("毎ターン %d%% の確率で爆発する。自分の HP は半分になり、周りの敵は消え、仲間の HP は半分になり、隣の道具は消え、隣の壁は崩れる。"),
	EffectClumsy:         phrase("投げた物と撃った矢が必ず外れ、狙った敵の足元に落ちる。敵が罠の上にいれば、その罠が敵に働く。"),
	EffectBlastGuard:     phrase("爆発（敵の爆発、地雷）で受けるダメージが半分になる。"),
	EffectWaterWalk:      phrase("水路の上を歩ける。水の上で外すと、水に落ちてどこかへ流される。"),
	EffectFloat:          phrase("浮いて、水路の上を渡れ、罠を踏まない。"),
	EffectSureThrow:      phrase("投げた物や撃った矢が外れず、よけられもしない。"),
	EffectWalls:          phrase("壁と床を行き来できる。壁の中では毎ターン HP が 10 減る（死ぬこともある）。壁の中で外すと、壁から出られなくなる。"),
	EffectCursePower:     phrase("持っている呪われた物 1 つにつき、ちからが %d 上がる（壺の中は数えない）。"),
	EffectUnknownPower:   phrase("持っている未識別の道具 1 種類につき、ちからが %d 上がる（壺の中と、店の売り物は数えない）。"),
	EffectNoStarve:       phrase("満腹度を吸われない（餓、腹減りの罠、飢餓の罠）。"),
	EffectPierce:         phrase("投げた物と撃った矢が、当たった敵を貫いて飛ぶ。"),
	EffectShooter:        phrase("撃った矢で与えるダメージが %d%% 増える。"),
	EffectHappy:          phrase("敵を倒して得る経験値が %d%% 増える。"),
	EffectStealth:        phrase("部屋に出入りしても、眠っている敵が起きない（モンスターハウスは別）。"),
	EffectBigStomach:     phrase("最大満腹度が %d 上がる。"),
	EffectBargain:        phrase("店の商品が %d%% 安くなる（値段で正体を見分けにくくなる）。"),
	EffectTrapper:        phrase("罠がすべて見え、歩いて罠を踏まない。向かってくる敵や、杖で送った敵が罠にかかり、地雷なら倒れる（浮いている敵はかからない）。"),
	EffectPlain:          phrase("道具を入れられるが、中の道具は使えず、割らないと取り出せない。"),
	EffectBottomless:     phrase("入れた道具は消える（入れるたびに容量が 1 つ減る）。割れると、その場所に落とし穴ができる（店の中と最後の階ではできない）。"),
	EffectSynthesis:      phrase("武器と盾は、先に入れた同じ種類のものに印と修正値が合成される（呪いと祝福も移り、両方あれば打ち消し合う）。同じ腕輪を入れるとひびが直る。草などの印は付かない（異種合成は合成する敵だけ）。中のものは出せない。装備中のものは外してから入れる。"),
	EffectHealPot:        phrase("道具を入れると HP が全部回復する。入れた道具はなくなり、壺の容量も 1 つ減る。"),
	EffectAppraise:       phrase("入れた道具が識別される（修正値や回数、呪いも分かる）。割らないと取り出せない。"),
	EffectBlessPot:       phrase("入れた道具が祝福される（呪われた物は呪いが解ける）。割らないと取り出せない。"),
	EffectCursePot:       phrase("入れた道具が呪われる（祝福された物は祝福が消える）。割らないと取り出せない。"),
	EffectClearPot:       phrase("入れた道具の呪いが解ける。割らないと取り出せない。"),
	EffectSlotPot:        phrase("入れた武器か盾の印の枠が 1 増える（10 まで）。割らないと取り出せない。"),
	EffectMendPot:        phrase("入れた腕輪のひびが直る。割らないと取り出せない。"),
	EffectSleepPot:       phrase("入れた物はそのまま入る。割れると、その部屋（通路では隣）にいる者が眠る（自分には効かない）。"),
	EffectSmokePot:       phrase("入れた物はそのまま入る。割れると、その部屋（通路では隣）にいる者が目つぶしになる（自分には効かない）。"),
	EffectIncenseGuard:   phrase("入れた道具は燃えてなくなり、150 ターン（フロアを出るまで）、フロアの全員の与えるダメージと受けるダメージが半分になる。"),
	EffectIncenseAttack:  phrase("入れた道具は燃えてなくなり、150 ターン（フロアを出るまで）、フロアの全員の与えるダメージと受けるダメージが 2 倍になる。"),
	EffectIncenseFire:    phrase("入れた道具は燃えてなくなり、150 ターン（フロアを出るまで）、フロアの誰も炎と爆発のダメージを受けない。"),
	EffectIncenseDodge:   phrase("入れた道具は燃えてなくなり、150 ターン（フロアを出るまで）、投げた物や矢がフロアの誰にも当たらない（狙った相手の足元に落ちる）。"),
	EffectIncenseWatch:   phrase("入れた道具は燃えてなくなり、150 ターン（フロアを出るまで）、道具を盗まれず、落とさず、合成する敵にも吸い込まれず、装備もはぎ取られない。"),
	EffectIncenseEcho:    phrase("入れた道具は燃えてなくなり、150 ターン（フロアを出るまで）、杖の魔法弾が当たった相手からはね返る（主人公の杖も、敵の魔法も）。"),
	EffectIncenseFog:     phrase("入れた道具は燃えてなくなり、150 ターン（フロアを出るまで）、フロアの誰も隣のマスまでしか見えない。"),
	EffectIncenseGravity: phrase("入れた道具は燃えてなくなり、150 ターン（フロアを出るまで）、誰もワープせず、浮遊の腕輪も効かない。浮いている敵は水路を渡れない。"),
	EffectRefresh:        phrase("悪い状態（混乱、鈍足、目つぶし、弱り）が治る。投げると、敵の悪い状態が治る。"),
	EffectForget:         phrase("識別した道具を 1 つ、何だったか忘れる。投げると、敵の能力を封印する。"),
	EffectAntidote:       phrase("下がったちからが最大まで戻る。投げると、毒を持つ敵は倒れ、ほかの敵は毒が治る。"),
	EffectStronger:       phrase("入れた武器と盾の修正値、杖の回数が 1〜3 上がる（ほかの道具はそのまま）。割らないと取り出せない。"),
	EffectWeaker:         phrase("入れた武器と盾の修正値、杖の回数が 1〜3 下がる（ほかの道具はそのまま）。割らないと取り出せない。"),
	EffectCash:           phrase("入れた道具がお金（店の買い取り値）になる。割らないと取り出せない。"),
	EffectChange:         phrase("入れた道具が別の道具に変わる（変わる先は専用の表から選ばれる）。割らないと取り出せない。"),
	EffectTunnel:         phrase("正面の壁を %d マス掘って通路にする（フロアの端、店、敵の手前まで）。上下左右にだけ振れて、斜めには魔法弾が出ない。"),
	EffectWall:           phrase("目の前の床か水に壁を作る。作った壁は攻撃すると崩れて床になる。"),
	EffectLeapTo:         phrase("魔法弾の当たった敵か壁の手前まで、自分が飛んでいく。"),
	EffectGuide:          phrase("フロアの階段の場所が分かる。"),
	EffectSlash:          phrase("部屋の敵（通路では隣の敵）に %d のダメージを与える。"),
	EffectWipe:           phrase("部屋の敵（通路では隣の敵）を倒す。店主には効かない。"),
	EffectNoTraps:        phrase("フロアの罠がすべて消える。"),
	EffectSeer:           phrase("そのフロアにいる間、フロアの敵の居場所が分かる。"),
	EffectGather:         phrase("フロアの道具（店の商品を除く）が自分の周りに集まる。"),
	EffectLost:           phrase("フロアのどこかへワープする。"),
	EffectOnigiri:        phrase("選んだ持ち物 1 つ（装備中の物を除く）がおにぎりになる。"),
	EffectPotUp:          phrase("選んだ壺の容量が 1 つ増える。"),
	EffectSuck:           phrase("選んだ壺の中身がすべて足元の周りに出てくる（どの壺でも）。"),
	EffectBless:          phrase("選んだ持ち物 1 つを祝福する。呪われた物は、呪いが解ける。"),
	EffectGatherFoes:     phrase("フロアの敵（店主を除く）と道具を自分の周りに集める。"),
	EffectTrouble:        phrase("HP が全回復し、困っていることを 1 つ（当てはまる中からランダムに）解決する：敵 2 体以上に囲まれている（隣の敵をかなしばり）、満腹度が半分以下（満腹にする）、呪われた物を装備している（装備をすべて解呪）、悪い状態（治す）、ちからが下がっている（最大まで戻す）。"),
	EffectPowerUp:        phrase("%d ターンの間、攻撃で与えるダメージが 1.5 倍になる。"),
	EffectPrevent:        phrase("悪い状態（混乱、鈍足、睡眠、口封じ、目つぶし、弱り）が治り、そのフロアにいる間は防ぐ。"),
	EffectBind:           phrase("隣の敵（壁の中の敵も）をかなしばりにする。攻撃されると解ける。"),
	EffectZowa:           phrase("隣の敵が %d ターンの間、自分を攻撃しようとすると反対の向きを攻撃する（そこに敵がいれば同士打ち）。その敵は特技を使わなくなる。"),
	EffectBigRoom:        phrase("フロアが 1 つの大部屋になる。店主は階段の横へ（代金を払っていなければ階段の上へ）移る。"),
	EffectMonsterRoom:    phrase("今いる部屋がモンスターハウスになる（眠った敵と道具が出る）。経験値や道具を稼げる。"),
	EffectCurse:          phrase("持ち物を %d つまで呪う（祝福された物は祝福が消える）。呪い力の腕輪と組み合わせられる。"),
	EffectTraps:          phrase("フロアの部屋に罠が 20 個ほど増える（見えている）。罠使いの腕輪や、敵を罠にかけるのに使える。"),
	EffectNoPickup:       phrase("そのフロアにいる間、道具を拾えなくなる（お金も）。"),
	EffectMute:           phrase("口がふさがり、そのフロアにいる間、草を飲んだり巻物を読んだりできなくなる。"),
	EffectSanctuary:      phrase("何も起こらない。床に置くと貼りつき（もう拾えない）、その上にいる間は敵が攻撃してこない。"),
	EffectBlank:          phrase("読むと、知っている（識別した）巻物の名前を書いて、その巻物として読める。"),
	EffectPlate:          phrase("選んだ武器か盾にサビよけの印【錆】が付く（枠が空いていて、サビよけのない物）。選んだ腕輪はひびが直る。"),
}

// magicTexts say what the effect of a bolt does to its target ("%s").
var magicTexts = map[MagicEffect]string{
	MagicWarp:      phrase("%sをどこかへワープさせる。"),
	MagicHaste:     phrase("%sを速くする。"),
	MagicBlow:      phrase("%sを 10 マス吹き飛ばす。"),
	MagicConfuse:   phrase("%sを混乱させる。"),
	MagicSlow:      phrase("%sを遅くする。"),
	MagicSleep:     phrase("%sを眠らせる。"),
	MagicSeal:      phrase("%sを封印する（敵は特技が、自分は口が封じられる）。"),
	MagicHalf:      phrase("%sの HP を半分にする。"),
	MagicQuarter:   phrase("%sの HP を 1/4 にする。"),
	MagicPull:      phrase("%sを、魔法弾を放った者の目の前まで引き寄せる。"),
	MagicHeal:      phrase("%sの HP を 100 回復する。"),
	MagicInvisible: phrase("%sの姿を見えなくする（目薬草で見える）。"),
	MagicTrip:      phrase("%sを転ばせ、次の行動を休ませる。敵は持ち物を一度落とす（盗まれた物は落とさない。倒すと落とす。合成の敵は、仲間も、合成した物を落とす）。"),
	MagicRevive:    phrase("%sに、そのフロアで倒れたらその場で HP 満タンで起き上がる力を与える（合成の敵は合成した物を落とす）。"),
	MagicRage:      phrase("%sを 20 ターン怒らせる（与えるダメージが 1.5 倍）。"),
	MagicWhiff:     phrase("%sを 15 ターン空振りさせる（通常の攻撃が当たらない。特技や射撃は当たる）。"),
	MagicDrain:     phrase("%sから HP を 50 吸い取る（自分の HP が回復する）。"),
	MagicLevel1:    phrase("%sのレベルを 1 下げる。"),
	MagicLevel3:    phrase("%sのレベルを 3 下げる。"),
	MagicBlind:     phrase("%sの目を見えなくする。"),
	MagicBind:      phrase("%sをかなしばりにする（敵は攻撃を受けるまで動けない。自分と仲間は、HP が減るか 20 ターンで解ける）。"),
	MagicLevelUp:   phrase("%sのレベルを 1 上げる。"),
	MagicUnhurt:    phrase("%sを 20 ターンの間無敵にする（ダメージを受けない）。"),
	MagicPoison:    phrase("%sに 5 のダメージを与え、自分ならちからを 1、敵なら攻撃力を半分に下げて遅くする。"),
}

// magicTargets are whom the effect of a bolt takes, by the category of
// the item that has it.
var magicTargets = map[Category]string{
	CategoryGrass:  phrase("飲んだ自分か、投げて当たった相手"),
	CategoryScroll: phrase("読むと、部屋の敵（通路では隣の敵）"),
	CategoryStaff:  phrase("振ると、魔法弾が当たった相手"),
}

// sealTexts say what each seal does ("%d" is its strength).
var sealTexts = map[SealEffect]string{
	SealAttack:      phrase("攻撃力 +%d。"),
	SealDefense:     phrase("防御力 +%d。"),
	SealCrit:        phrase("%d%% の確率で会心の一撃（2 倍のダメージ）。"),
	SealSure:        phrase("外れるはずの攻撃の %d%% が当たる。"),
	SealCounter:     phrase("受けたダメージの %d%% を相手に返す。"),
	SealNoRust:      phrase("武器と盾がサビない（サビを吹きかける敵には、代わりに印を消される）。"),
	SealNoHunger:    phrase("お腹が減る速さが %d%% 遅くなる。"),
	SealThree:       phrase("正面に加えて、左右の斜め前にも %d%% のダメージで攻撃する。"),
	SealNoTheft:     phrase("%d%% の確率で盗みを防ぐ。"),
	SealDodge:       phrase("敵の攻撃が当たる確率が %d%% 下がる。"),
	SealCritGuard:   phrase("敵の痛恨の一撃で受けるダメージを %d%% 減らす。"),
	SealDodgeThrown: phrase("飛んできた道具（矢を含む。貫通の矢とはね返されたものは除く）を %d%% の確率でよけ、足元に落とす（足元の罠は発動する）。"),
	SealSleepBlow:   phrase("正面の敵に当てると、%d%% の確率で眠らせる。"),
	SealConfuseBlow: phrase("正面の敵に当てると、%d%% の確率で混乱させる。"),
	SealSlowBlow:    phrase("正面の敵に当てると、%d%% の確率で鈍足にする。"),
	SealSealBlow:    phrase("正面の敵に当てると、%d%% の確率で能力を封印する。"),
	SealPoisonBlow:  phrase("正面の敵に当てると、%d%% の確率で毒（ダメージと、攻撃力半分、鈍足）。"),
	SealBindBlow:    phrase("正面の敵に当てると、%d%% の確率でかなしばりにする。"),
	SealBlowAway:    phrase("正面の敵に当てると、%d%% の確率で吹き飛ばす。"),
	SealDig:         phrase("正面の壁を攻撃すると掘れる（フロアの端と店は掘れない）。掘るたびに %d%% の確率で武器の修正値が 1 下がり、攻撃力が 0 になると掘れない。"),
	SealDesperate:   phrase("HP が最大の 1/3 以下のとき、与えるダメージが %d%% 増える。"),
	SealHappy:       phrase("敵を倒して得る経験値が %d%% 増える。"),
	SealDouble:      phrase("%d%% の確率で、正面の敵をもう一度攻撃する。"),
	SealGrow:        phrase("装備して階段を降りると、%d%% の確率で修正値が +1（+20 まで）。"),
	SealNoSleep:     phrase("%d%% の確率で睡眠を防ぐ。"),
	SealNoConfuse:   phrase("%d%% の確率で混乱を防ぐ。"),
	SealNoBlind:     phrase("%d%% の確率で目つぶしを防ぐ。"),
	SealNoWeak:      phrase("%d%% の確率で弱り（攻撃力・防御力の低下）を防ぐ。"),
	SealNoCurse:     phrase("%d%% の確率で呪いを防ぐ。"),
	SealNoStarve:    phrase("%d%% の確率で、満腹度を吸われるのと腹減りの罠を防ぐ。"),
	SealNoTrap:      phrase("%d%% の確率で、歩いて踏んだ罠が発動しない。"),
	SealBlastGuard:  phrase("爆発で受けるダメージを %d%% 減らす。"),
	SealReflect:     phrase("敵が振った杖の魔法弾を、%d%% の確率ではね返す。"),
	SealHeavy:       phrase("お腹が減る速さが %d%% 速くなる。"),
	SealArmor:       phrase("受けるダメージを %d%% 減らすが、お腹が減る速さが %d%% 速くなる（満腹度が 0 なら減らさない）。"),
	SealFine:        phrase("HP が満タンのとき、受けるダメージを %d%% 減らす。"),
	SealSlay:        phrase("%s の敵に与えるダメージが %d%% 増える。"),
	SealReach:       phrase("正面の隣に敵がいなければ、2 マス先の敵を %d%% のダメージで攻撃する。"),
	SealNoSealing:   phrase("%d%% の確率で封印（口封じ）を防ぐ。"),
	SealNoPoison:    phrase("%d%% の確率で毒（ちからが下がる）を防ぐ。"),
	SealFireGuard:   phrase("炎（龍の炎、投げられた火炎草）で受けるダメージを %d%% 減らす。"),
}

// sealText says what the seal sd does at the strength n (a seal of
// slaying names its target).
func sealText(sd *SealDef, n int) string {
	t := sealTexts[sd.Effect]
	if sd.Effect == SealSlay {
		return trf(t, sd.Target, n)
	}
	if sd.Effect == SealArmor {
		return trf(t, n, int(math.Round(armorHunger*float64(n))))
	}
	return withStrength(t, n)
}

// usePrefixes say when the effect of an item of each category happens.
var usePrefixes = map[Category]string{
	CategoryBracelet: phrase("装備している間、"),
	CategoryGrass:    phrase("飲むと、"),
	CategoryScroll:   phrase("読むと、"),
	CategoryStaff:    phrase("振ると、"),
	CategoryFood:     phrase("食べると、"),
}

// effectText says what the effect of def does.
func effectText(def *ItemDef) string {
	if poisonous(def) {
		return tr("当たった敵の攻撃力を半分にする（1 体に 1 回）。")
	}
	t, ok := effectTexts[def.Effect]
	// An effect of another category of the same name is not its own: a
	// magic, then (Shougo 2026-12-06: the staff of 回復 told the bracelet
	// of 回復's, regeneration). Not the staff of 引き寄せ: its own below.
	if ok && !slices.Contains(effects[def.Category], def.Effect) && def.Effect != EffectGatherFoes {
		if _, magic := magicTexts[MagicEffect(def.Effect)]; magic && castable(def.Category, MagicEffect(def.Effect)) {
			ok = false
		}
	}
	if !ok {
		if m, ok := magicTexts[MagicEffect(def.Effect)]; ok && castable(def.Category, MagicEffect(def.Effect)) {
			return trf(m, magicTargets[def.Category])
		}
		return tr("特に効果はない。")
	}
	if def.Category == CategoryPot {
		return tr(t)
	}
	if def.Effect == EffectGatherFoes && def.Category == CategoryStaff {
		t = phrase("魔法弾の当たった敵を目の前まで、道具を足元まで引き寄せる（手前のほう）。")
	}
	if def.Effect == EffectSenseEnemy && def.Strength == 0 {
		t = phrase("フロアの敵の居場所が分かる。")
	}
	if def.Effect == EffectSenseStairs && def.Strength == 0 {
		t = phrase("フロアの階段の場所が分かる。")
	}
	if def.Effect == EffectFood && def.Strength >= mostFullness {
		// (The giant onigiri: as much as the stomach holds.)
		t = phrase("満腹度が最大まで回復する。")
	}
	if def.Category == CategoryFood && def.Charges[0] > 0 {
		return withPrefix(def.Category, withStrength(t, def.Strength)) + trf("満腹のときに食べると、最大満腹度が %d 上がる。", def.Charges[0])
	}
	if slices.Contains(wholeTexts, def.Effect) {
		return withStrength(t, def.Strength)
	}
	return withPrefix(def.Category, withStrength(t, def.Strength))
}

// wholeTexts are the effects whose text says itself when it happens: no
// prefix (復活の草: "飲むと、持っていると、…").
var wholeTexts = []Effect{EffectRevive, EffectBlank}

// withPrefix is text (translated) after when an item of category c does
// it (usePrefixes): "飲むと、" then the text, with no space in Japanese,
// one in English.
func withPrefix(c Category, text string) string {
	return trf("%s%s", tr(usePrefixes[c]), text)
}

// withStrength is t (a phrase) translated, with n in it if it has a
// place for it.
func withStrength(t string, n int) string {
	if strings.Contains(t, "%d") {
		return trf(t, n)
	}
	return tr(t)
}

// info returns the lines that describe it: what it is, its numbers, and
// what it does, as far as the player knows.
func (g *Game) info(it *Item) []string {
	if it.Unmasked {
		return []string{
			trf("%s（道具に化けた魔物）", it.Mimic.Name),
			tr("使う、投げる、置くと、隣に現れて襲ってくる。"),
			tr("次のフロアに持って行っても現れる。"),
		}
	}
	def := it.Def
	lines := []string{trf("%s（%s）", g.describe(it), string(def.Category))}
	if !g.identified[def.ID] {
		lines = append(lines, tr("正体はまだ分からない。使うか識別すると分かる。"))
		return append(lines, g.shopInfo(it)...)
	}
	switch def.Category {
	case CategoryWeapon, CategoryShield:
		what := phrase("攻撃力")
		thrown := tr("投げて当てると、攻撃力を矢の攻撃力として敵を傷つけ、なくなる。")
		if def.Category == CategoryShield {
			what = phrase("防御力")
			thrown = tr("投げて当てると、防御力を矢の攻撃力として敵を傷つけ、なくなる。")
		}
		if it.Known && it.Relic > 0 {
			lines = append(lines, trf("%s %d（基本 %d、神器 %+d、修正値 %+d）", what, it.Strength(), def.Strength, it.RelicBonus, it.Upgrade))
		} else if it.Known {
			lines = append(lines, trf("%s %d（基本 %d、修正値 %+d）", what, it.Strength(), def.Strength, it.Upgrade))
		} else if it.Sure != 0 {
			lines = append(lines, trf("%s %d+?（基本 %d、分かっている修正値 %+d。残りは装備するか識別すると分かる）", what, max(def.Strength+it.Sure, 0), def.Strength, it.Sure))
		} else {
			lines = append(lines, trf("%s %d+?（修正値は装備するか識別すると分かる）", what, def.Strength))
		}
		if b, ok := relicBonuses[it.Relic]; ok {
			// (Claude's playtest, 2026-12-24: 9 of a base of 3, and
			// nothing told where the 6 came from.)
			lines = append(lines, trf("神器：同じ種類のふつうの物より強い（%s %+d〜%+d）。", what, b[0], b[1]))
		}
		lines = append(lines, trf("印 %d/%d", len(it.Seals), it.slots()))
		lines = append(lines, g.kindInfo(def)...)
		lines = append(lines, thrown)
		if it.curseKnown() {
			lines = append(lines, tr("呪われている（装備すると外せない）"))
		}
		if sd := g.Dungeon.SealOn(def.Seal, def.Category); sd != nil {
			merged := trf("　別の%sに合成すると【%s】：%s", string(def.Category), sd.Glyph, sealText(sd, sd.AsSeal))
			if sd.AsSeal == 0 {
				merged = trf("　別の%sに合成しても、印にはならない。", string(def.Category))
			}
			lines = append(lines,
				trf("[%s]素の能力：%s", sd.Glyph, sealText(sd, sd.Strength)), merged)
		}
		for _, s := range it.Seals {
			sd := g.Dungeon.SealOn(s, def.Category)
			if sd == nil {
				continue
			}
			lines = append(lines, trf("【%s】%s：%s", s, sd.Name, sealText(sd, sd.AsSeal)))
		}
	case CategoryArrow:
		lines = append(lines, trf("攻撃力 %d。%d 本。装備すると撃てる。", def.Strength, it.Count))
		if def.Effect != "" {
			lines = append(lines, effectText(def))
		}
	case CategoryBracelet:
		if sd := g.Dungeon.Seal(def.Seal); sd != nil && def.Effect == "" {
			lines = append(lines, withPrefix(def.Category, sealText(sd, g.Dungeon.Rules.braceletSeal(sd))))
		} else {
			lines = append(lines, effectText(def))
			if slices.ContainsFunc(g.Inventory, func(o *Item) bool { return o != it && o.Def == def }) {
				lines = append(lines, tr("同じ腕輪を 2 つ着けても、効果は 1 つぶん。"))
			}
		}
		if it.curseKnown() {
			lines = append(lines, tr("呪われている（装備すると外せない）"))
		}
		switch {
		case def.Crack == 0:
			lines = append(lines, tr("ひびは入らない。"))
		default:
			lines = append(lines, trf("ひび %d/%d（効果が出たフロアを出るとき、ひびが入ることがある。先に外しても同じ。2 個着けると入りやすい）", it.Cracks, g.Dungeon.Rules.CrackStages))
		}
	case CategoryStaff:
		lines = append(lines, effectText(def))
		if it.Known {
			lines = append(lines, trf("残り %d 回。", it.Charges))
		} else {
			lines = append(lines, tr("残りの回数は分からない。"))
		}
	case CategoryMoney:
		lines = append(lines,
			trf("投げて当てると %d のダメージ（金額の 1/%d、防御は効かない）。", max(it.Amount/g.Dungeon.Rules.GoldThrow, 1), g.Dungeon.Rules.GoldThrow),
			tr("「財布に入れる」と所持金になる。"))
	case CategoryPot:
		lines = append(lines, effectText(def))
		if it.Known {
			lines = append(lines, trf("あと %d 個入る（%d 個入っている）。", it.Charges-len(it.Contents), len(it.Contents)))
		}
		if holds(def.Effect) {
			lines = append(lines, trf("割れると、中の物は周り %d マスまでの空いた床に落ちる。空きが足りない分は消える（通路では消えやすい）。", landReach))
		}
	default:
		lines = append(lines, effectText(def))
	}
	if it.curseKnown() && !it.worn() {
		lines = append(lines, tr("呪われている（使えない）"))
	}
	if it.blessKnown() {
		switch {
		// (Of a scroll not known, as of the others: the line must not
		// tell it is 吸い出し.)
		case spares(it) || def.Category == CategoryScroll && !g.identified[def.ID]:
			lines = append(lines, tr("祝福されている（一度使ってもなくならない。悪い効果を一度防ぐ）"))
		case def.Category == CategoryStaff:
			lines = append(lines, tr("祝福されている（振っても回数が減らない。悪い効果を一度防ぐ）"))
		default:
			lines = append(lines, tr("祝福されている（悪い効果を一度防ぐ）"))
		}
	}
	lines = append(lines, g.materialInfo(def)...)
	return append(lines, g.shopInfo(it)...)
}

// standardSlots are the slots for seals of most weapons and shields.
const standardSlots = 3

// kindInfo tells what the kind def of weapon or shield is for, beside the
// others (Shougo 2026-12-06: one with no ability, 万能の盾, told nothing):
// its strength among those of the dungeon, and its slots.
func (g *Game) kindInfo(def *ItemDef) []string {
	n, rank := 0, 1
	for _, o := range g.Dungeon.Items {
		if o.Category == def.Category {
			n++
			if o.Strength > def.Strength {
				rank++
			}
		}
	}
	what := phrase("攻撃力")
	if def.Category == CategoryShield {
		what = phrase("防御力")
	}
	lines := []string{trf("%sは%s %d 種のうち %d 番目に高い。", what, string(def.Category), n, rank)}
	switch {
	case def.Slots > standardSlots:
		lines = append(lines, trf("印の枠が多い（%d。ふつうは %d）：合成の土台に向く。", def.Slots, standardSlots))
	case def.Slots < standardSlots:
		lines = append(lines, trf("印の枠が少ない（%d。ふつうは %d）。", def.Slots, standardSlots))
	case def.Seal == "":
		lines = append(lines, trf("素の能力はなく、印の枠はふつう（%d）。", def.Slots))
	}
	return lines
}

// isMaterial says whether def is a material of mixed synthesis (異種合成):
// no weapon nor shield, with a seal for one.
func (g *Game) isMaterial(def *ItemDef) bool {
	return len(g.materialInfo(def)) > 0
}

// materialInfo says what seal def gives, as a material merged into a
// weapon or a shield (異種合成; none for others).
func (g *Game) materialInfo(def *ItemDef) []string {
	if def.Seal == "" || def.Category == CategoryWeapon || def.Category == CategoryShield {
		return nil
	}
	var lines []string
	for _, c := range []Category{CategoryWeapon, CategoryShield} {
		if s := g.Dungeon.SealOn(def.Seal, c); s != nil {
			lines = append(lines, trf("%sに異種合成すると【%s】%s：%s（合成する敵に%sを飲ませてから、これを飲ませる）", string(c), s.Glyph, s.Name,
				sealText(s, s.AsSeal), string(c)))
		}
	}
	return lines
}

// showInfo shows the description of it.
func (g *Game) showInfo(it *Item) {
	lines := g.info(it)
	g.Prompt = &Prompt{Title: commandInfo, Choices: lines, kind: promptInfo}
}
