package org.art.db.common;

import java.util.ArrayList;
import java.util.List;
import java.util.Objects;

public class Filter {
	private final Comparison comparison;
	private final String field;
	private final Object value;
	private final Object value2;
	
	
	public Filter(Comparison comparison, String field, Object value, Object value2)  {
		this.comparison = comparison;
		this.field = field;
		this.value = value;
		this.value2 = value2;
	}
	
	public Filter(Comparison comparison, String field, Object value)  {
		this(comparison, field, value, null);
	}
	
	

	public Comparison getComparison() {
		return comparison;
	}
	
	public String getField() {
		return field;
	}
	

	public Key getKey() {
		return this.value instanceof Comparable comp ? new Key(comp) : null;
	}
	
	public Key getKey2() {
		return this.value2 instanceof Comparable comp ? new Key(comp) : null;
	}
	public List<Key> getKeys() {
		
		List<Key> result = new ArrayList<>();
		
		if (this.value instanceof List list) {
			for (Object item : list) {
				result.add(new Key((Comparable<?>)item));
			}
		}
		
		return result;
	}
	
	public Object getValue() {
		return value;
	}
	
	public Object getValue2() {
		return value2;
	}

	
	@Override
	public int hashCode() {
		return Objects.hash(comparison, field, value, value2);
	}

	@Override
	public boolean equals(Object obj) {
		if (this == obj)
			return true;
		if (obj == null)
			return false;
		if (getClass() != obj.getClass())
			return false;
		Filter other = (Filter) obj;
		return comparison == other.comparison && Objects.equals(field, other.field)
				&& Objects.equals(value, other.value) && Objects.equals(value2, other.value2);
	}

	@Override
	public String toString() {
		return "Filter [comparison=" + comparison + ", field=" + field + ", value=" + value + ", value2=" + value2
				+ "]";
	}
}
