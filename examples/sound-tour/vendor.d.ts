interface VendorAnimal {
    name: string;
}

interface VendorRegistry {
    admit(animals: VendorAnimal[]): void;
}

interface VendorOptions {
    label?: string;
}

interface VendorHolder {
    pet: VendorAnimal;
}
