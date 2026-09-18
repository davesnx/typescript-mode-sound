//// [tests/cases/compiler/soundMethodContravariance.ts] ////

//// [soundMethodContravariance.ts]
class Animal {}
class Dog extends Animal {
    bark(): void {}
}

// Method-syntax members are ordinarily bivariant in their parameter: this compiles today.
// Under sound mode this is a real hole (study 01 §2.6): `s.adopt(new Cat())` would be valid by
// ShelterMethod's own declared type, but `d.bark()` inside this implementation assumes every
// argument is a Dog.
interface ShelterMethod {
    adopt(a: Animal): void;
}
const byMethod: ShelterMethod = { adopt(d: Dog) { d.bark(); } };

// A function-typed property is already checked contravariantly via strictFunctionTypes, in both
// sound=true and sound=false: unaffected by this gate, already an error today.
interface ShelterProp {
    adopt: (a: Animal) => void;
}
const byProp: ShelterProp = { adopt(d: Dog) { d.bark(); } };

// class ... implements is checked through the same signature-compatibility path, so the same
// bivariance hole closes here too, with no separate fix (council2-soundness F7).
class Shelter implements ShelterMethod {
    adopt(d: Dog) {
        d.bark();
    }
}

//// [declaredShelter.d.ts]
interface DeclaredShelter {
    adopt(a: Animal): void;
}

//// [consumeDeclared.ts]
// DeclaredShelter's `adopt` is declared in a .d.ts file: the trust-boundary rule (§A) means
// sound mode's method-contravariance gate does not apply to it, so this stays accepted under
// sound=true too, exactly as it compiles today.
const consumerAdopt: DeclaredShelter = { adopt(d: Dog) { d.bark(); } };


//// [soundMethodContravariance.js]
"use strict";
class Animal {
}
class Dog extends Animal {
    bark() { }
}
const byMethod = { adopt(d) { d.bark(); } };
const byProp = { adopt(d) { d.bark(); } };
// class ... implements is checked through the same signature-compatibility path, so the same
// bivariance hole closes here too, with no separate fix (council2-soundness F7).
class Shelter {
    adopt(d) {
        d.bark();
    }
}
//// [consumeDeclared.js]
"use strict";
// DeclaredShelter's `adopt` is declared in a .d.ts file: the trust-boundary rule (§A) means
// sound mode's method-contravariance gate does not apply to it, so this stays accepted under
// sound=true too, exactly as it compiles today.
const consumerAdopt = { adopt(d) { d.bark(); } };
